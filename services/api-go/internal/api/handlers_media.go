package api

import (
	"bytes"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Bas-travel/tep/services/api-go/internal/httpx"
	"github.com/Bas-travel/tep/services/api-go/internal/media"
	"github.com/Bas-travel/tep/services/api-go/internal/objstore"
)

var uploadTypes = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

// presignUpload returns a short-lived PUT URL for direct-to-storage uploads. Keys are namespaced by purpose and user,
// with an unguessable name, so a client can never overwrite another user's object.
//
// Uploads land under "incoming/", which is NOT publicly readable (and expires after a day). Nothing a client sends
// is ever served as-is: the client calls POST /v1/media/finalize, the API validates and re-encodes the image (EXIF,
// GPS location and other metadata removed) and writes it to the public key that posts and listings reference.
func (s *Server) presignUpload(w http.ResponseWriter, r *http.Request, uid int64) {
	var in struct {
		ContentType string `json:"contentType"`
		Purpose     string `json:"purpose"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Invalid(w, r, fe("body", err.Error()))
		return
	}
	var errs []httpx.FieldError
	ext, okType := uploadTypes[in.ContentType]
	if !okType {
		errs = append(errs, fe("contentType", "must be image/jpeg, image/png or image/webp"))
	}
	switch in.Purpose {
	case "post_image", "avatar":
	case "listing_image":
		// Listing media is managed by approved partners and by staff/admin; travelers and moderators never upload it.
		allowed := false
		err := s.repo.Tx(r.Context(), func(tx Tx) error {
			u, e := tx.UserByID(uid, false)
			if e != nil {
				return e
			}
			switch u.Role {
			case RoleAdmin, RoleStaff:
				allowed = true
			case RolePartner:
				p, e := tx.PartnerByUser(uid, false)
				allowed = e == nil && p != nil && p.Status == "approved"
			}
			return nil
		})
		if s.fail(w, r, err) {
			return
		}
		if !allowed {
			httpx.WriteProblem(w, r, 403, httpx.CodeForbidden, "Forbidden", "listing images are managed by approved partners and staff")
			return
		}
	default:
		errs = append(errs, fe("purpose", "must be listing_image, post_image or avatar"))
	}
	if len(errs) > 0 {
		httpx.Invalid(w, r, errs...)
		return
	}
	key := incomingPrefix + in.Purpose + "/" + itoa64(uid) + "/" + randID("") + ext
	const ttl = 10 * time.Minute
	var url string
	if s.cfg.S3AccessKey == "" || s.cfg.S3Endpoint == "" {
		if s.cfg.APIMode != "mock" {
			httpx.WriteProblem(w, r, 503, httpx.CodeInternal, "Service Unavailable", "object storage is not configured")
			return
		}
		url = "https://mock.tep.local/upload/" + key // DEV mock mode: nothing is stored
	} else {
		sg := objstore.Signer{Endpoint: s.cfg.S3Endpoint, Bucket: s.cfg.S3Bucket, Region: s.cfg.S3Region, AccessKey: s.cfg.S3AccessKey, SecretKey: s.cfg.S3SecretKey}
		var err error
		if url, err = sg.Presign("PUT", key, ttl, s.now()); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	httpx.WriteJSON(w, 200, map[string]any{"uploadUrl": url, "objectKey": key, "expiresIn": int(ttl.Seconds())})
}

const (
	incomingPrefix   = "incoming/"
	maxUploadBytes   = 10 << 20
	avatarMaxSide    = 512
	maxConcurrentImg = 2 // decoding large photos is memory-heavy: bound it per process
)

// incoming/<purpose>/<uid>/<random>.<ext>, exactly as presignUpload builds it.
var incomingKey = regexp.MustCompile(`^incoming/(listing_image|post_image|avatar)/([0-9]+)/([0-9a-f]{8,64})\.(jpg|png|webp)$`)

var imgSem = make(chan struct{}, maxConcurrentImg)

// finalizeUpload turns a raw upload into a public, metadata-free image:
// GET incoming object → validate + re-encode (internal/media) → PUT public key → DELETE raw.
// Rejected uploads are deleted too. In DEV mock mode (no object store) it only maps the key.
func (s *Server) finalizeUpload(w http.ResponseWriter, r *http.Request, uid int64) {
	var in struct {
		ObjectKey string `json:"objectKey"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		httpx.Invalid(w, r, fe("body", err.Error()))
		return
	}
	m := incomingKey.FindStringSubmatch(in.ObjectKey)
	if m == nil {
		httpx.Invalid(w, r, fe("objectKey", "must be the objectKey returned by /media/presign"))
		return
	}
	if m[2] != itoa64(uid) { // never reveal or touch another user's upload
		httpx.WriteProblem(w, r, 404, httpx.CodeNotFound, "Not Found", "upload not found")
		return
	}
	purpose, name := m[1], m[3]
	publicKeyFor := func(ext string) string { return purpose + "/" + m[2] + "/" + name + ext }

	if s.cfg.S3AccessKey == "" || s.cfg.S3Endpoint == "" {
		if s.cfg.APIMode != "mock" {
			httpx.WriteProblem(w, r, 503, httpx.CodeInternal, "Service Unavailable", "object storage is not configured")
			return
		}
		key := publicKeyFor("." + m[4]) // DEV mock mode: nothing was stored, nothing to process
		httpx.WriteJSON(w, 200, map[string]any{"objectKey": key, "publicUrl": "https://mock.tep.local/" + key})
		return
	}

	internal := s.cfg.S3InternalEndpoint
	if internal == "" {
		internal = s.cfg.S3Endpoint
	}
	store := objstore.Client{Signer: objstore.Signer{Endpoint: internal, Bucket: s.cfg.S3Bucket, Region: s.cfg.S3Region,
		AccessKey: s.cfg.S3AccessKey, SecretKey: s.cfg.S3SecretKey}, Now: s.now}
	ctx := r.Context()
	discardRaw := func() {
		if err := store.Delete(ctx, in.ObjectKey); err != nil {
			s.log.Warn("media: raw upload not deleted", "key", in.ObjectKey, "err", err)
		}
	}

	raw, err := store.Get(ctx, in.ObjectKey, maxUploadBytes)
	switch {
	case errors.Is(err, objstore.ErrNotFound):
		httpx.Invalid(w, r, fe("objectKey", "no upload found for this key (not uploaded yet, already finalized or expired)"))
		return
	case errors.Is(err, objstore.ErrTooLarge):
		discardRaw()
		httpx.Invalid(w, r, fe("file", "image is larger than 10 MB"))
		return
	case err != nil:
		s.fail(w, r, err)
		return
	}

	lim := media.Limits{MaxBytes: maxUploadBytes}
	if purpose == "avatar" {
		lim.MaxSide = avatarMaxSide
	}
	select {
	case imgSem <- struct{}{}:
	case <-ctx.Done():
		return
	}
	img, err := media.Process(bytes.NewReader(raw), lim)
	<-imgSem
	if err != nil {
		discardRaw()
		httpx.Invalid(w, r, fe("file", mediaErrorMessage(err)))
		return
	}

	key := publicKeyFor(img.Ext) // extension follows the REAL type, not the declared one
	if err := store.Put(ctx, key, img.ContentType, img.Data); err != nil {
		s.fail(w, r, err)
		return
	}
	discardRaw()
	publicURL := strings.TrimRight(s.cfg.S3Endpoint, "/") + "/" + s.cfg.S3Bucket + "/" + key
	httpx.WriteJSON(w, 200, map[string]any{"objectKey": key, "publicUrl": publicURL, "contentType": img.ContentType,
		"width": img.Width, "height": img.Height, "bytes": len(img.Data)})
}

func mediaErrorMessage(err error) string {
	switch {
	case errors.Is(err, media.ErrTooLarge):
		return "image is larger than 10 MB"
	case errors.Is(err, media.ErrUnsupported):
		return "only JPEG, PNG or WebP images are accepted"
	case errors.Is(err, media.ErrAnimated):
		return "animated images are not supported"
	case errors.Is(err, media.ErrDimensions):
		return "image dimensions are out of range"
	default:
		return "file is not a valid image"
	}
}

func itoa64(n int64) string { return strconv.FormatInt(n, 10) }
