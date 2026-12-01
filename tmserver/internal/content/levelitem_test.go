package content

import (
	"strings"
	"testing"
)

func TestParseLevelItems(t *testing.T) {
	const src = `# SEQUENCIA, LEVEL, CLASSE, TYPE, ITEM
#ID LEVEL CLASSE TYPE ITEM

0   29    0       1   1147 43 3 2 20 42 40
30  149   0      -1   2368 15 15 15 15 15 15
bad line here
1   500   0       1   1159 43 3 2 20 74 12
`
	got, err := parseLevelItems(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("rows = %d, want 2", len(got))
	}
	want := LevelItem{Level: 29, Class: 0, Type: 1, Index: 1147, Effects: [3][2]uint8{{43, 3}, {2, 20}, {42, 40}}}
	if got[0] != want {
		t.Errorf("row 0 = %+v, want %+v", got[0], want)
	}
	if got[1].Type != -1 || got[1].Index != 2368 {
		t.Errorf("row 1 = %+v", got[1])
	}
}

func TestLoadLevelItemsShipped(t *testing.T) {
	rows, err := LoadLevelItems("../../../Release/TMsrv/run/LevelItem.txt")
	if err != nil {
		t.Skip("content tree not present:", err)
	}
	if len(rows) < 100 {
		t.Errorf("rows = %d, want the shipped table", len(rows))
	}
}
