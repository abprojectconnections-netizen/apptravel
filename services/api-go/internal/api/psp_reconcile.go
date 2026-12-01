package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Bas-travel/tep/services/api-go/internal/httpx"
	"github.com/Bas-travel/tep/services/api-go/internal/stripe"
)

// PSP reconciliation repairs payments whose webhook never arrived (outage, misconfigured endpoint, dropped
// delivery). It only ever moves an intent out of "pending" on evidence from Stripe itself; anything ambiguous
// (amount mismatch, missing at Stripe, duplicate objects) is reported for a human and left untouched.
const (
	pspMinAge       = 10 * time.Minute // leave room for the webhook and for Search API lag
	pspAbandonAfter = 24 * time.Hour   // unpaid card/PromptPay intents are cancelled after this
	pspBatch        = 100
)

type PSPIssue struct {
	IntentID string `json:"intentId"`
	Kind     string `json:"kind"` // amount_mismatch | missing_at_provider | ambiguous | provider_error | unknown_status
	Detail   string `json:"detail"`
}

type PSPReconcileReport struct {
	Checked    int        `json:"checked"`
	Succeeded  int        `json:"succeeded"` // paid at Stripe, now confirmed here
	Failed     int        `json:"failed"`    // cancelled at Stripe, now failed here
	Abandoned  int        `json:"abandoned"` // unpaid past pspAbandonAfter: cancelled at Stripe and failed here
	StillOpen  int        `json:"stillOpen"` // legitimately still in progress
	Issues     []PSPIssue `json:"issues"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt time.Time  `json:"finishedAt"`
}

var errPSPDisabled = conflict("provider reconciliation needs Stripe test mode (STRIPE_SECRET_KEY) to be configured")

// ReconcilePSP checks one batch of stale pending intents against Stripe.
func (s *Server) ReconcilePSP(ctx context.Context) (PSPReconcileReport, error) {
	rep := PSPReconcileReport{StartedAt: s.now(), Issues: []PSPIssue{}}
	if s.stripe == nil {
		return rep, errPSPDisabled
	}
	var stale []*intentRec
	if err := s.repo.Tx(ctx, func(tx Tx) (e error) {
		stale, e = tx.StalePendingIntents(s.now().Add(-pspMinAge), pspBatch)
		return
	}); err != nil {
		return rep, err
	}
	for _, pi := range stale {
		if ctx.Err() != nil {
			break
		}
		rep.Checked++
		s.reconcileOne(ctx, pi, &rep)
	}
	rep.FinishedAt = s.now()
	return rep, nil
}

func (s *Server) reconcileOne(ctx context.Context, pi *intentRec, rep *PSPReconcileReport) {
	issue := func(kind, detail string) {
		rep.Issues = append(rep.Issues, PSPIssue{IntentID: pi.ID, Kind: kind, Detail: detail})
	}
	remote, found, err := s.lookup(ctx, pi)
	switch {
	case errors.Is(err, stripe.ErrAmbiguous):
		issue("ambiguous", "more than one Stripe PaymentIntent carries this intent_id")
		return
	case err != nil:
		s.log.Warn("psp reconcile: lookup failed", "intent", pi.ID, "err", err)
		issue("provider_error", "lookup failed; will retry on the next run")
		return
	case !found:
		issue("missing_at_provider", "no Stripe PaymentIntent with this intent_id")
		return
	}
	switch remote.Status {
	case "succeeded":
		if remote.Amount != satang(pi.Amount) || remote.Currency != stripeCurrency {
			issue("amount_mismatch", "Stripe amount/currency differs from the stored intent; left pending")
			return
		}
		if s.settle(ctx, pi.ID, "succeeded", issue) {
			rep.Succeeded++
		}
	case "canceled":
		if s.settle(ctx, pi.ID, "failed", issue) {
			rep.Failed++
		}
	case "requires_payment_method", "requires_confirmation", "requires_action":
		if s.now().Sub(pi.Created) < pspAbandonAfter {
			rep.StillOpen++
			return
		}
		// Stripe refuses to cancel an intent that is processing or already paid, so a payment racing with
		// this call is never lost: the error leaves the intent pending for the webhook or the next run.
		after, err := s.stripe.Cancel(ctx, remote.ID, "abandoned", "tep-abandon-"+pi.ID)
		if err != nil || after.Status != "canceled" {
			s.log.Warn("psp reconcile: cancel refused", "intent", pi.ID, "err", err, "status", after.Status)
			issue("provider_error", "could not cancel the abandoned intent; will retry on the next run")
			return
		}
		if s.settle(ctx, pi.ID, "failed", issue) {
			rep.Abandoned++
		}
	case "processing", "requires_capture":
		rep.StillOpen++
	default:
		issue("unknown_status", "Stripe status "+remote.Status)
	}
}

// lookup reads the provider object: directly by the stored Stripe id when there is one (migration 0008+),
// otherwise via Search on metadata.intent_id (older rows). The object must point back to this intent.
func (s *Server) lookup(ctx context.Context, pi *intentRec) (stripe.Remote, bool, error) {
	if pi.ProviderRef == "" {
		return s.stripe.FindByIntentID(ctx, pi.ID)
	}
	rm, err := s.stripe.Retrieve(ctx, pi.ProviderRef)
	if errors.Is(err, stripe.ErrNotFound) {
		return stripe.Remote{}, false, nil
	}
	if err != nil {
		return stripe.Remote{}, false, err
	}
	if rm.Metadata["intent_id"] != pi.ID {
		return stripe.Remote{}, false, stripe.ErrAmbiguous
	}
	return rm, true, nil
}

// settle applies the provider outcome under a row lock. A webhook may have won the race; that is fine
// (finishIntent is a no-op once the intent left "pending") and is not counted as a change here.
func (s *Server) settle(ctx context.Context, intentID, status string, issue func(kind, detail string)) bool {
	changed := false
	err := s.repo.Tx(ctx, func(tx Tx) error {
		pi, e := tx.GetIntent(intentID, true)
		if e != nil {
			return e
		}
		if pi.Status != "pending" {
			return nil
		}
		changed = true
		return s.finishIntent(tx, pi, status)
	})
	if err != nil {
		s.log.Error("psp reconcile: apply failed", "intent", intentID, "err", err)
		issue("provider_error", "could not apply the Stripe outcome; will retry on the next run")
		return false
	}
	return changed
}

// RunPSPReconciler runs ReconcilePSP every `every` until ctx is cancelled. Safe with several API replicas:
// every state change is applied under a row lock and is idempotent.
func (s *Server) RunPSPReconciler(ctx context.Context, every time.Duration) {
	if s.stripe == nil || every <= 0 {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			rep, err := s.ReconcilePSP(ctx)
			if err != nil {
				s.log.Error("psp reconcile failed", "err", err)
				continue
			}
			if rep.Checked > 0 {
				s.log.Info("psp reconcile", "checked", rep.Checked, "succeeded", rep.Succeeded, "failed", rep.Failed,
					"abandoned", rep.Abandoned, "stillOpen", rep.StillOpen, "issues", len(rep.Issues))
			}
		}
	}
}

// adminPSPReconcile runs one reconciliation batch on demand (admin-only, audited).
func (s *Server) adminPSPReconcile(w http.ResponseWriter, r *http.Request, a actor) {
	rep, err := s.ReconcilePSP(r.Context())
	if s.fail(w, r, err) {
		return
	}
	if err := s.repo.Tx(r.Context(), func(tx Tx) error {
		return s.audit(tx, a, "admin.payment.psp_reconcile", "payment", 0, map[string]any{
			"checked": rep.Checked, "succeeded": rep.Succeeded, "failed": rep.Failed, "abandoned": rep.Abandoned, "issues": len(rep.Issues),
		})
	}); err != nil {
		s.log.Error("psp reconcile: audit failed", "err", err)
	}
	httpx.WriteJSON(w, 200, rep)
}
