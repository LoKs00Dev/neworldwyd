package main

import "testing"

func TestGuildMarkID(t *testing.T) {
	for name, want := range map[string]int{"c01000001.bmp": 1, "c00000123.bmp": 123, "c02010042.bmp": 42} {
		if got, ok := guildMarkID(name); !ok || got != want {
			t.Errorf("guildMarkID(%q) = %d,%v, want %d,true", name, got, ok, want)
		}
	}
	for _, name := range []string{"", "c0100000.bmp", "x01000001.bmp", "c01000001.png", "c0100../..bmp", "c0100-001.bmp"} {
		if _, ok := guildMarkID(name); ok {
			t.Errorf("guildMarkID(%q) accepted", name)
		}
	}
}
