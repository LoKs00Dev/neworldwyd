package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOnlineStatsKeepsDailyPeak(t *testing.T) {
	s := &onlineStats{}
	day := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	get := func() (r onlineReport) {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, nil)
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	s.set(5, day)
	s.set(2, day.Add(time.Hour))
	if r := get(); r.Online != 2 || r.PeakToday != 5 {
		t.Errorf("got %+v, want online 2 peak 5", r)
	}
	s.set(1, day.AddDate(0, 0, 1))
	if r := get(); r.PeakToday != 1 {
		t.Errorf("peak = %d on a new day, want 1", r.PeakToday)
	}
}
