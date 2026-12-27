package main

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// onlineStats is the players-online report the portal shows. The game loop
// writes it and the status HTTP server reads it, hence the lock.
type onlineStats struct {
	mu   sync.Mutex
	last onlineReport
	day  int // year day of the peak
}

type onlineReport struct {
	Online    int   `json:"online"`
	PeakToday int   `json:"peak_today"`
	UpdatedAt int64 `json:"updated_at_unix"`
}

func (s *onlineStats) set(online int, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := now.YearDay(); d != s.day {
		s.day, s.last.PeakToday = d, 0
	}
	s.last = onlineReport{online, max(s.last.PeakToday, online), now.Unix()}
}

func (s *onlineStats) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	r := s.last
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(r) // the client went away: nothing to do
}
