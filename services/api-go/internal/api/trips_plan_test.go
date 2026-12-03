package api

import "testing"

// Manual trip planning ported from sabai_app: name + start date, activities per day, delete.
func TestTripPlanning(t *testing.T) {
	e := newEnv(t, nil)
	tok := e.login()
	other := e.loginAs("staff@tep.dev")

	for _, rt := range [][2]string{{"DELETE", "/v1/trips/saved/1"}, {"POST", "/v1/trips/saved/1/items"}} {
		if code, _, _ := e.do(rt[0], rt[1], "", map[string]any{}); code != 401 {
			t.Errorf("%s %s without token = %d", rt[0], rt[1], code)
		}
	}

	t.Run("create validation", func(t *testing.T) {
		for _, bad := range []map[string]any{
			{"destination": "เชียงใหม่", "days": 61},                           // manual max 60
			{"destination": "เชียงใหม่", "days": 15, "source": "ai"},           // generated max 14
			{"destination": "เชียงใหม่", "days": 3, "startDate": "2027-13-01"}, // not a date
			{"destination": "เชียงใหม่", "days": 3, "startDate": "03/01/2027"},
			{"destination": "เชียงใหม่", "days": 3, "name": string(make([]rune, 121))},
		} {
			if code, m, _ := e.do("POST", "/v1/trips/saved", tok, bad); code != 422 {
				t.Errorf("want 422 for %v, got %d %v", bad, code, m)
			}
		}
	})

	// A long manual trip with a name and start date.
	code, tm, _ := e.do("POST", "/v1/trips/saved", tok, map[string]any{
		"name": "  ทริปเหนือหน้าหนาว ", "destination": "เชียงใหม่", "days": 30, "startDate": "2027-01-10",
	})
	if code != 201 || tm["name"] != "ทริปเหนือหน้าหนาว" || tm["startDate"] != "2027-01-10" || tm["source"] != "manual" {
		t.Fatal(code, tm)
	}
	if _, has := tm["itinerary"]; has {
		t.Fatal("a fresh manual trip has no itinerary yet", tm)
	}
	id := itoa(tm["id"].(float64))
	itemsPath := "/v1/trips/saved/" + id + "/items"

	t.Run("add item validation", func(t *testing.T) {
		for _, bad := range []map[string]any{
			{"day": 1, "text": "  "},
			{"day": 0, "text": "x"},
			{"day": 31, "text": "x"}, // beyond trip.days
			{"day": 1, "text": "x", "time": "25:00"},
			{"day": 1, "text": "x", "time": "9:00"},
			{"day": 1, "text": "x", "endTime": "10:00"},                  // end without start
			{"day": 1, "text": "x", "time": "10:00", "endTime": "09:59"}, // end before start
			{"day": 1, "text": string(make([]rune, 201))},
		} {
			if code, m, _ := e.do("POST", itemsPath, tok, bad); code != 422 {
				t.Errorf("want 422 for %v, got %d %v", bad, code, m)
			}
		}
		if code, _, _ := e.do("POST", "/v1/trips/saved/9999/items", tok, map[string]any{"day": 1, "text": "x"}); code != 404 {
			t.Errorf("unknown trip = %d", code)
		}
		if code, _, _ := e.do("POST", itemsPath, other, map[string]any{"day": 1, "text": "x"}); code != 404 {
			t.Errorf("another user's trip = %d", code)
		}
	})

	t.Run("add items keeps days ordered", func(t *testing.T) {
		code, m, _ := e.do("POST", itemsPath, tok, map[string]any{"day": 3, "text": "ดอยสุเทพ", "place": "วัดพระธาตุดอยสุเทพ", "time": "08:00", "endTime": "10:30"})
		if code != 201 {
			t.Fatal(code, m)
		}
		if code, m, _ = e.do("POST", itemsPath, tok, map[string]any{"day": 1, "text": "ถึงเชียงใหม่"}); code != 201 {
			t.Fatal(code, m)
		}
		if code, m, _ = e.do("POST", itemsPath, tok, map[string]any{"day": 3, "text": "นิมมาน", "time": "18:00"}); code != 201 {
			t.Fatal(code, m)
		}
		days := m["itinerary"].(map[string]any)["days"].([]any)
		if len(days) != 2 {
			t.Fatal("want days 1 and 3 only", days)
		}
		d1, d3 := days[0].(map[string]any), days[1].(map[string]any)
		if d1["day"].(float64) != 1 || d3["day"].(float64) != 3 || d3["title"] != "วันที่ 3" {
			t.Fatal(days)
		}
		items := d3["items"].([]any)
		first := items[0].(map[string]any)
		if len(items) != 2 || first["text"] != "ดอยสุเทพ" || first["endTime"] != "10:30" || first["place"] != "วัดพระธาตุดอยสุเทพ" ||
			items[1].(map[string]any)["text"] != "นิมมาน" {
			t.Fatal(items)
		}
		// The GET view matches what the write returned.
		_, got, _ := e.do("GET", "/v1/trips/saved/"+id, tok, nil)
		if len(got["itinerary"].(map[string]any)["days"].([]any)) != 2 || got["name"] != "ทริปเหนือหน้าหนาว" {
			t.Fatal(got)
		}
	})

	t.Run("generated itineraries carry day numbers", func(t *testing.T) {
		res := map[string]any{"days": []any{
			map[string]any{"day": 7, "title": "A", "items": []any{}}, // client numbers are not trusted
			map[string]any{"title": "B", "items": []any{map[string]any{"time": "09:00", "text": "x", "place": "y"}}},
		}, "budgetBreakdown": []any{}}
		code, m, _ := e.do("POST", "/v1/trips/saved", tok, map[string]any{"destination": "ภูเก็ต", "days": 2, "itinerary": res, "source": "ai"})
		if code != 201 {
			t.Fatal(code, m)
		}
		_, got, _ := e.do("GET", "/v1/trips/saved/"+itoa(m["id"].(float64)), tok, nil)
		days := got["itinerary"].(map[string]any)["days"].([]any)
		if days[0].(map[string]any)["day"].(float64) != 1 || days[1].(map[string]any)["day"].(float64) != 2 {
			t.Fatal(days)
		}
	})

	t.Run("delete", func(t *testing.T) {
		if code, _, _ := e.do("DELETE", "/v1/trips/saved/"+id, other, nil); code != 404 {
			t.Fatalf("another user deleting = %d", code)
		}
		if code, _, _ := e.do("DELETE", "/v1/trips/saved/"+id, tok, nil); code != 204 {
			t.Fatalf("delete = %d", code)
		}
		if code, _, _ := e.do("GET", "/v1/trips/saved/"+id, tok, nil); code != 404 {
			t.Fatalf("after delete GET = %d", code)
		}
		if code, _, _ := e.do("DELETE", "/v1/trips/saved/"+id, tok, nil); code != 404 {
			t.Fatalf("second delete = %d", code)
		}
		if code, _, _ := e.do("DELETE", "/v1/trips/saved/abc", tok, nil); code != 404 {
			t.Fatalf("bad id = %d", code)
		}
	})
}
