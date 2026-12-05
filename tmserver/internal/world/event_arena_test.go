package world

import "testing"

func TestIsEventArenaGenerator(t *testing.T) {
	for idx, want := range map[int]bool{4852: false, 4853: true, 4888: true, 4889: false} {
		if got := IsEventArenaGenerator(idx); got != want {
			t.Errorf("IsEventArenaGenerator(%d) = %v, want %v", idx, got, want)
		}
	}
}
