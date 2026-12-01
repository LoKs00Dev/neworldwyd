package main

import "testing"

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
