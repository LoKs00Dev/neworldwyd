package content

import (
	"strings"
	"testing"
)

// QuestDiaria.txt is whitespace-separated, 17 integers per quest
// (BASE_ReadQuestDiaria, Server.cpp:114).
func TestParseDailyQuests(t *testing.T) {
	got, err := parseDailyQuests(strings.NewReader(
		"0 0 000 0 0 0 0 0 0 0 0 0 0 0 0 0 0\n1 1 202 20 203 10 204 50 2000000 100000 419 61 5 0 0 0 0\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := DailyQuest{
		Index: 1, Mob: [3]int16{202, 203, 204}, Qty: [3]int16{20, 10, 50},
		Exp: 2000000, Gold: 100000, Item: 419, Effects: [3][2]uint8{{61, 5}},
	}
	if len(got) != 1 || got[1] != want {
		t.Errorf("quests = %+v, want only %+v", got, want)
	}
}

func TestParseDailyQuestsRejectsShortRow(t *testing.T) {
	if _, err := parseDailyQuests(strings.NewReader("1 1 202 20\n")); err == nil {
		t.Error("truncated row accepted")
	}
}
