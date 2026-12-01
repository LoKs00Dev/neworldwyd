package content

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// LevelItem is one TMsrv/run/LevelItem.txt row: the item DoItemLevel
// (Server.cpp:9744) drops in the cargo when a Mortal reaches Level (BaseScore,
// 0-based). Class 4 means every class; Type follows the file header
// (-1 every class and build, 0 or 4 every build, 1 STR, 2 INT, 3 DEX).
type LevelItem struct {
	Level   int
	Class   int
	Type    int
	Index   int16
	Effects [3][2]uint8
}

// LoadLevelItems parses LevelItem.txt ("id level class type item ef1 ev1 ef2 ev2
// ef3 ev3"). Lines that are not 11 integers ('#' comments, blanks) are skipped,
// as the legacy sscanf loop leaves them empty (ReadLevelItemConfig,
// Server.cpp:9669).
func LoadLevelItems(path string) ([]LevelItem, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("content: open LevelItem: %w", err)
	}
	defer f.Close()
	return parseLevelItems(f)
}

func parseLevelItems(r io.Reader) ([]LevelItem, error) {
	var out []LevelItem
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 11 {
			continue
		}
		var v [11]int
		ok := true
		for i := range v {
			n, err := strconv.Atoi(fields[i])
			if err != nil {
				ok = false
				break
			}
			v[i] = n
		}
		if !ok || v[4] <= 0 || v[1] < 0 || v[1] >= 400 {
			continue
		}
		it := LevelItem{Level: v[1], Class: v[2], Type: v[3], Index: int16(v[4])}
		for k := range it.Effects {
			it.Effects[k] = [2]uint8{uint8(v[5+2*k]), uint8(v[6+2*k])}
		}
		out = append(out, it)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("content: read LevelItem: %w", err)
	}
	return out, nil
}
