package handler

import "testing"

func TestSelectScreenFace(t *testing.T) {
	for _, tc := range []struct {
		face        uint16
		class       int
		classMaster uint8
		want        uint16
	}{
		{22, 0, 2, 21}, // mortal with an arch face
		{24, 2, 1, 24}, // arch: MortalFace 17 -> 17+7
		{25, 3, 1, 24},
		{32, 0, 1, 34},
		{6, 1, 1, 6}, // ordinary face untouched
	} {
		if got := selectScreenFace(tc.face, tc.class, tc.classMaster); got != tc.want {
			t.Errorf("selectScreenFace(%d,%d,%d) = %d, want %d", tc.face, tc.class, tc.classMaster, got, tc.want)
		}
	}
}
