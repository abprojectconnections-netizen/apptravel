package api

import (
	"fmt"
	"time"
)

type Settings struct {
	Language      string        `json:"language"`
	Currency      string        `json:"currency"`
	Theme         string        `json:"theme"`
	Notifications NotifySetting `json:"notifications"`
}

type NotifySetting struct {
	Push  bool `json:"push"`
	Email bool `json:"email"`
	Trip  bool `json:"trip"`
	Promo bool `json:"promo"`
}

type UserCoupon struct {
	ID          int64   `json:"id"`
	Code        string  `json:"code"`
	Title       string  `json:"title"`
	Detail      string  `json:"detail"`
	MinSpend    float64 `json:"minSpend"`
	MaxDiscount float64 `json:"maxDiscount"`
	Expiry      string  `json:"expiry"`
	Status      string  `json:"status"`
	pct         float64
}

type Notification struct {
	ID        int64     `json:"id"`
	Type      string    `json:"type"`
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"createdAt"`
}

type ItineraryItem struct {
	Time    string `json:"time"`
	EndTime string `json:"endTime,omitempty"`
	Text    string `json:"text"`
	Place   string `json:"place"`
}

type ItineraryDay struct {
	Day   int             `json:"day,omitempty"` // 1-based day number; days without activities may be absent
	Title string          `json:"title"`
	Items []ItineraryItem `json:"items"`
}

type BudgetLine struct {
	Label string  `json:"label"`
	Value float64 `json:"value"`
}

type ItineraryResult struct {
	Days            []ItineraryDay `json:"days"`
	BudgetBreakdown []BudgetLine   `json:"budgetBreakdown"`
}

type SavedTripInput struct {
	Name        string           `json:"name,omitempty"`      // optional user title, max 120 runes
	StartDate   string           `json:"startDate,omitempty"` // optional YYYY-MM-DD
	Destination string           `json:"destination"`
	Days        int              `json:"days"`
	Travelers   int              `json:"travelers"`
	Budget      float64          `json:"budget"`
	Itinerary   *ItineraryResult `json:"itinerary,omitempty"`
	Source      string           `json:"source"`
}

type SavedTrip struct {
	ID int64 `json:"id"`
	SavedTripInput
}

// TripItemInput adds one activity to a day of a saved trip (POST /v1/trips/saved/{tripId}/items).
type TripItemInput struct {
	Day     int    `json:"day"`               // 1..trip.days
	Time    string `json:"time,omitempty"`    // optional HH:MM
	EndTime string `json:"endTime,omitempty"` // optional HH:MM, not before Time
	Text    string `json:"text"`              // 1..200 runes
	Place   string `json:"place,omitempty"`   // optional, max 190 runes; used for map links
}

type Review struct {
	ID        int64     `json:"id"`
	ItemName  string    `json:"itemName"`
	ItemType  string    `json:"itemType"`
	Rating    int       `json:"rating"`
	Comment   string    `json:"comment"`
	CreatedAt time.Time `json:"createdAt"`
}

type SupportTicket struct {
	ID        int64         `json:"id"`
	Subject   string        `json:"subject"`
	Message   string        `json:"message"`
	Status    string        `json:"status"` // open | answered | resolved
	CreatedAt time.Time     `json:"createdAt"`
	Replies   []TicketReply `json:"replies"`
}

type TicketReply struct {
	ID         int64     `json:"id"`
	AuthorRole string    `json:"authorRole"` // traveler | staff | admin
	AuthorName string    `json:"authorName"`
	Message    string    `json:"message"`
	CreatedAt  time.Time `json:"createdAt"`
}

type SharedTrip struct {
	Days   int      `json:"days"`
	Budget float64  `json:"budget"`
	Styles []string `json:"styles"`
}

type Post struct {
	ID          int64       `json:"id"`
	AuthorID    string      `json:"authorId"`
	Type        string      `json:"type"`
	Destination string      `json:"destination"`
	GroupID     *int64      `json:"groupId"`
	Text        string      `json:"text"`
	LikeCount   int         `json:"likeCount"`
	HasImage    bool        `json:"hasImage"`
	SharedTrip  *SharedTrip `json:"sharedTrip"`
	CreatedAt   time.Time   `json:"createdAt"`

	AuthorName   string `json:"authorName,omitempty"`
	CommentCount int    `json:"commentCount"`
	Liked        bool   `json:"liked"`
	Saved        bool   `json:"saved"`
}

type ItineraryJob struct {
	JobID    string           `json:"jobId"`
	Status   string           `json:"status"`
	Degraded bool             `json:"degraded"`
	Result   *ItineraryResult `json:"result,omitempty"`
}

type Comment struct {
	ID           int64     `json:"id"`
	AuthorID     string    `json:"authorId"`
	AuthorName   string    `json:"authorName,omitempty"`
	Text         string    `json:"text"`
	LikeCount    int       `json:"likeCount"`
	IsBestAnswer bool      `json:"isBestAnswer"`
	CreatedAt    time.Time `json:"createdAt"`
}

type PostDetail struct {
	Post
	Comments []Comment `json:"comments"`
}

type Group struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Destination *string `json:"destination"`
	MemberCount int     `json:"memberCount"`
	GradientCSS string  `json:"gradientCss"`
}

type GroupDetail struct {
	Group
	Rules  []string `json:"rules"`
	Joined bool     `json:"joined"`
}

type MemberProfile struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Level         string `json:"level"`
	Bio           string `json:"bio"`
	FollowerCount int    `json:"followerCount"`
	Following     bool   `json:"following"`
}

func buildItinerary(dest string, days int, budget float64, travelers int) *ItineraryResult {
	if travelers < 1 {
		travelers = 1
	}
	res := &ItineraryResult{}
	for d := 1; d <= days; d++ {
		res.Days = append(res.Days, ItineraryDay{
			Day:   d,
			Title: fmt.Sprintf("วันที่ %d · %s", d, dest),
			Items: []ItineraryItem{
				{Time: "09:00", Text: "อาหารเช้าและเดินเล่นย่านท้องถิ่น", Place: dest},
				{Time: "13:00", Text: "มื้อกลางวันร้านแนะนำ", Place: dest},
				{Time: "16:00", Text: "เที่ยวจุดชมวิว/แลนด์มาร์ก", Place: dest},
				{Time: "19:00", Text: "มื้อเย็นและพักผ่อน", Place: dest},
			},
		})
	}
	res.BudgetBreakdown = []BudgetLine{
		{"ที่พัก", round2(budget * 0.40)}, {"อาหาร", round2(budget * 0.25)},
		{"เดินทาง", round2(budget * 0.20)}, {"กิจกรรม", round2(budget * 0.15)},
	}
	return res
}
