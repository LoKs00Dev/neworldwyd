package handler

import (
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

func TestTradeModeRefusal(t *testing.T) {
	for _, tc := range []struct {
		name                string
		myPK, theirPK       bool
		myBlock, theirBlock bool
		want                string
	}{
		{name: "open"},
		{name: "my PK mode", myPK: true, want: nnCantTradePKMode},
		{name: "their PK mode", theirPK: true, want: nnCantTradePKMode},
		{name: "my whisper block", myBlock: true, want: nnDenyWhisper},
		{name: "their whisper block", theirBlock: true, want: nnDenyWhisper},
		{name: "PK first", myBlock: true, theirPK: true, want: nnCantTradePKMode},
	} {
		got := tradeModeRefusal(&world.Session{Whisper: tc.myBlock}, &world.Session{Whisper: tc.theirBlock},
			&world.Entity{PKMode: tc.myPK}, &world.Entity{PKMode: tc.theirPK})
		if got != tc.want {
			t.Errorf("%s: refusal = %q, want %q", tc.name, got, tc.want)
		}
	}
}
