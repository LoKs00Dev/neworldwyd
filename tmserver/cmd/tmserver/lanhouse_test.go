package main

import (
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestLanHouseContent boots the shipped NPCGener and checks the three Lan House
// rooms: which monsters stand there, their EXP and life, that no drop is an item
// the server does not know, and that nobody spawns inside a wall.
func TestLanHouseContent(t *testing.T) {
	release := filepath.Join("..", "..", "..", "Release")
	heights, err := content.LoadHeightMap(filepath.Join(release, "TMsrv", "run", "HeightMap.dat"))
	if err != nil {
		t.Fatal(err)
	}
	items, err := content.LoadItemList(filepath.Join(release, "Common", "ItemList.csv"))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	w := world.New(world.Config{GridDim: 4096}, log, nil, nil)
	spawnNPCs(w, release, nil, false, nil, log)

	rooms := []struct {
		name           string
		x1, y1, x2, y2 int16
		mobs           string
		count          int
		exp            int64
		hp             []int32
	}{
		{"N", 3581, 3583, 3705, 3705, "PerGagoil PerSpider PerKnight PerGorgon", 90, 660, []int32{8000, 12000}},
		{"M", 3717, 3463, 3833, 3577, "PerBear PerAmon PerEnt PerWolf", 90, 700, []int32{32000}},
		{"A", 3851, 3595, 3977, 3707, "Cursed_Templar Cursed_Ranger Cursed_Sorcerer Cursed_Shaman", 12, 6500, []int32{10000}},
	}
	for _, r := range rooms {
		count, walls := 0, 0
		seen := map[string]int{}
		for id := world.MaxUser; id < world.MaxMob; id++ {
			e := w.Entity(id)
			if e == nil || e.X < r.x1 || e.X > r.x2 || e.Y < r.y1 || e.Y > r.y2 {
				continue
			}
			count++
			kind := strings.TrimSuffix(e.Name, "_")
			seen[kind]++
			if !strings.Contains(" "+r.mobs+" ", " "+kind+" ") {
				t.Errorf("Lan %s: unexpected mob %q", r.name, e.Name)
			}
			if heights.At(int(e.X), int(e.Y)) == 127 {
				walls++
			}
			okHP := false
			for _, hp := range r.hp {
				okHP = okHP || e.MaxHP == hp
			}
			if e.Exp != r.exp || !okHP {
				t.Errorf("Lan %s: %s exp %d hp %d", r.name, e.Name, e.Exp, e.MaxHP)
			}
			for slot, it := range e.Carry {
				if _, known := items.Get(int(it.Index)); it.Index != 0 && !known {
					t.Errorf("Lan %s: %s slot %d drops unknown item %d", r.name, e.Name, slot, it.Index)
				}
			}
		}
		t.Logf("Lan %s: %d mobs %v, %d in walls", r.name, count, seen, walls)
		if count != r.count || len(seen) != 4 || walls != 0 {
			t.Errorf("Lan %s: %d mobs (want %d), kinds %v, %d in walls", r.name, count, r.count, seen, walls)
		}
	}
}
