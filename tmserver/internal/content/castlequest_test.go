package content

import "testing"

func TestLoadCastleQuestsReal(t *testing.T) {
	quests, err := LoadCastleQuests(release(t, "Common", "Settings", "CastleQuest.txt"))
	if err != nil {
		t.Skipf("CastleQuest.txt unavailable: %v", err)
	}
	if len(quests) != 1 {
		t.Fatalf("quests = %d, want 1", len(quests))
	}
	q := quests[0]
	// The castle Zakum blocks of NPCGener.txt; the file used to name 6058-6105,
	// which lie outside the castle.
	if q.MobInitial != 1562 || q.MobEnd != 1608 || q.Boss != [2]int{1608, 1608} {
		t.Fatalf("mob range/boss = %d..%d %v", q.MobInitial, q.MobEnd, q.Boss)
	}
	if len(q.Prize) != 1 || q.Prize[0].Index != 5338 || !q.PartyPrize || q.QuestTime != 300 {
		t.Fatalf("prize/party/time = %+v/%v/%d", q.Prize, q.PartyPrize, q.QuestTime)
	}
}
