package main

import (
	"os"
	"testing"
)

const sample = `#include "x.h"
#define OPEN {
struct STRUCT_ITEM
{
	short sIndex;
};

int table[] = { 1, 2, 3 };

// void Fake() { }
int CMob::GetLevel(int a,
                   int b)
{
	const char *s = "}";
	if (a) { return b; }
	return 0;
}
/* { */
void Tick()
{
}
`

func TestParseUnits(t *testing.T) {
	got := parseUnits(sample)
	want := []unit{
		{Name: "struct STRUCT_ITEM", Start: 3, End: 6},
		{Name: "CMob::GetLevel", Start: 11, End: 17},
		{Name: "Tick", Start: 19, End: 21},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d units, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if *got[i] != w {
			t.Errorf("unit %d = %+v, want %+v", i, *got[i], w)
		}
	}
}

func TestMarkPortedResolvesByModule(t *testing.T) {
	tm := &cppFile{Module: "TMSrv", Path: "TMSrv/Server.cpp", Units: []*unit{{Name: "A", Start: 10, End: 20}}}
	db := &cppFile{Module: "DBSrv", Path: "DBSrv/Server.cpp", Units: []*unit{{Name: "B", Start: 10, End: 20}}}
	markPorted([]*cppFile{tm, db}, []citation{{module: "DBSrv", base: "Server.cpp", from: 15, to: 15}})
	if tm.Units[0].Ported || !db.Units[0].Ported {
		t.Errorf("TMSrv ported=%v DBSrv ported=%v, want false/true", tm.Units[0].Ported, db.Units[0].Ported)
	}
}

func TestSplitBigUnits(t *testing.T) {
	got := split([]*unit{{Name: "Big", Start: 1, End: 250}, {Name: "Small", Start: 251, End: 260}}, 100)
	want := []unit{{"Big#1", 1, 100, false}, {"Big#2", 101, 200, false}, {"Big#3", 201, 250, false}, {"Small", 251, 260, false}}
	if len(got) != len(want) {
		t.Fatalf("got %d units, want %d", len(got), len(want))
	}
	for i, w := range want {
		if *got[i] != w {
			t.Errorf("unit %d = %+v, want %+v", i, *got[i], w)
		}
	}
}

func TestMarkNamed(t *testing.T) {
	f := &cppFile{Units: []*unit{
		{Name: "Exec_MSG_Trade", Start: 1, End: 50},     // Go mentions _MSG_Trade
		{Name: "GetLevel", Start: 51, End: 60},          // no '_': never by name
		{Name: "BASE_Big#1", Start: 61, End: 160},       // first block: yes
		{Name: "BASE_Big#2", Start: 161, End: 260},      // later block: no
		{Name: "Exec_MSG_Motion", Start: 261, End: 270}, // not mentioned
	}}
	markNamed([]*cppFile{f}, map[string]bool{"_MSG_Trade": true, "GetLevel": true, "BASE_Big": true})
	want := []bool{true, false, true, false, false}
	for i, w := range want {
		if f.Units[i].Ported != w {
			t.Errorf("%s ported=%v, want %v", f.Units[i].Name, f.Units[i].Ported, w)
		}
	}
}

func TestUpdateDoc(t *testing.T) {
	path := t.TempDir() + "/README.md"
	in := "# T\n" + blockStart + "\nold\n" + blockEnd + "\nfim\n"
	if err := os.WriteFile(path, []byte(in), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := updateDoc(path, "NEW\n"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	want := "# T\n" + blockStart + "\nNEW\n" + blockEnd + "\nfim\n"
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if err := os.WriteFile(path, []byte("sem marcadores"), 0o644); err != nil {
		t.Fatal(err)
	}
	if updateDoc(path, "x") == nil {
		t.Error("missing markers: want error")
	}
}

func TestParseRange(t *testing.T) {
	for _, tt := range []struct {
		in       string
		from, to int
	}{{"12", 12, 12}, {"3-9", 3, 9}, {"9-3", 9, 9}} {
		if f, to := parseRange(tt.in); f != tt.from || to != tt.to {
			t.Errorf("parseRange(%q) = %d,%d want %d,%d", tt.in, f, to, tt.from, tt.to)
		}
	}
}

func TestExclude(t *testing.T) {
	files := []*cppFile{{Module: "TMSrv", Path: "TMSrv/a.cpp", Units: []*unit{
		{Name: "Ported", Start: 1, End: 10, Ported: true},
		{Name: "WinMain#1", Start: 11, End: 30},
		{Name: "Gap", Start: 31, End: 35},
	}}}
	list, err := parseExclusions("# nota\nTMSrv/a.cpp WinMain#1 # janela do Windows\nTMSrv/a.cpp Ported # já portado\n")
	if err != nil {
		t.Fatal(err)
	}
	out, stale := exclude(files, list)
	if out.Units != 1 || out.Lines != 20 {
		t.Errorf("excluded %d units %d lines, want 1 and 20", out.Units, out.Lines)
	}
	// A ported unit is never dropped, so that entry is stale.
	if len(stale) != 1 || stale[0].unit != "Ported" {
		t.Errorf("stale = %+v", stale)
	}
	r := report(files)
	if r.Total.Lines != 15 || r.Total.LinesPorted != 10 || len(r.Missing) != 1 {
		t.Errorf("after exclusion: %+v missing %v", r.Total, r.Missing)
	}
}

func TestParseExclusionsNeedsReason(t *testing.T) {
	if _, err := parseExclusions("TMSrv/a.cpp Gap\n"); err == nil {
		t.Error("an entry without a reason must be refused")
	}
	list, err := parseExclusions("Basedef.h * # só declarações\n")
	if err != nil || len(list) != 1 || list[0].unit != "*" {
		t.Errorf("whole file entry = %+v, %v", list, err)
	}
}
