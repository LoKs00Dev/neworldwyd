package content

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// DailyQuest is one row of QuestDiaria.txt (STRUCT_QUEST).
type DailyQuest struct {
	Index   int16
	Mob     [3]int16 // monster faces (Equip[0].sIndex)
	Qty     [3]int16
	Exp     int64
	Gold    int32
	Item    int16
	Effects [3][2]uint8 // reward item (effect, value) pairs
}

const dailyQuestFields = 17

// LoadDailyQuests reads QuestDiaria.txt into a map keyed by quest index; index 0
// means "no quest" and is dropped.
func LoadDailyQuests(path string) (map[int]DailyQuest, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("content: open QuestDiaria: %w", err)
	}
	defer f.Close()
	return parseDailyQuests(f)
}

func parseDailyQuests(r io.Reader) (map[int]DailyQuest, error) {
	quests := map[int]DailyQuest{}
	sc := bufio.NewScanner(r)
	for line := 1; sc.Scan(); line++ {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 {
			continue
		}
		if len(fields) != dailyQuestFields {
			return nil, fmt.Errorf("content: QuestDiaria line %d: %d fields, want %d", line, len(fields), dailyQuestFields)
		}
		var v [dailyQuestFields]int64
		for i, s := range fields {
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("content: QuestDiaria line %d: %w", line, err)
			}
			v[i] = n
		}
		if v[0] == 0 {
			continue
		}
		q := DailyQuest{Index: int16(v[0]), Exp: v[8], Gold: int32(v[9]), Item: int16(v[10])}
		for i := range q.Mob { // v[1] is the level column, unused by the legacy
			q.Mob[i], q.Qty[i] = int16(v[2+2*i]), int16(v[3+2*i])
			q.Effects[i] = [2]uint8{uint8(v[11+2*i]), uint8(v[12+2*i])}
		}
		quests[int(q.Index)] = q
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("content: read QuestDiaria: %w", err)
	}
	return quests, nil
}
