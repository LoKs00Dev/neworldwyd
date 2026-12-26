package main

import (
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/content"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/refine"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// TestShippedDropsKeepProgression boots the shipped mobs, whose drops follow the
// droplist site, and checks what a drop swap must not break: every item exists,
// quest items still have a mob that drops them, and the shops no longer give
// away the zero-price items, except the only source of the Lan House entries.
func TestShippedDropsKeepProgression(t *testing.T) {
	release := filepath.Join("..", "..", "..", "Release")
	items, err := content.LoadItemList(filepath.Join(release, "Common", "ItemList.csv"))
	if err != nil {
		t.Fatal(err)
	}
	prices := items.Prices()
	log := slog.New(slog.DiscardHandler)
	w := world.New(world.Config{GridDim: 4096}, log, nil, nil)
	spawnNPCs(w, release, nil, false, nil, log)

	drops := map[int16]int{}
	unknown := map[int16]string{}
	rations := 0
	shops := map[string]map[int16]bool{"Aki": {}, "Martin": {}, "Creta": {}, "Ferreiro": {}, "Arnod": {}, "Martin of Armia": {}, "Rapein": {}, "Rainy": {}}
	for id := world.MaxUser; id < world.MaxMob; id++ {
		e := w.Entity(id)
		if e == nil {
			continue
		}
		if e.Name == "C._de_Montaria" {
			for _, it := range e.Carry {
				if it.Index != 0 {
					rations++
					if refine.Amount(it) != 10 {
						t.Errorf("ration %d sold in packs of %d, want 10", it.Index, refine.Amount(it))
					}
				}
			}
		}
		shop := shops[e.Name]
		if e.Name == "Martin" && e.X > 2000 {
			shop = shops["Martin of Armia"] // the other Martin stands in the Nightmare
		}
		for _, it := range e.Carry {
			if it.Index == 0 {
				continue
			}
			// Indexes up to 390 never drop; 5347 is an old Morcego entry the swap left alone.
			if _, known := items.Get(int(it.Index)); !known && e.Merchant == 0 && it.Index > 390 && it.Index != 5347 {
				unknown[it.Index] = e.Name
			}
			if shop != nil {
				shop[it.Index] = true
			} else if e.Merchant == 0 {
				drops[it.Index]++
			}
		}
	}
	if len(unknown) != 0 {
		t.Errorf("mobs drop items missing from ItemList: %v", unknown)
	}
	if rations != 15 {
		t.Errorf("mount trader sells %d rations, want 15", rations)
	}
	quest := []int16{
		451, 452, 465, 466, 467, 469, // gate keys
		524, 542, 772, 1752, 1753, 1758, // Orc emblem, Odin stones, lord stones
		4038, 4039, 4040, 4041, 4042, // daily quest tickets
		4106, 4107, 4108, 4109, 4117, 4118, 4120, 4121, // crystals and quest drops
		3338,
	}
	for _, idx := range quest {
		if drops[idx] == 0 {
			t.Errorf("quest item %d has no mob left dropping it", idx)
		}
	}
	for name, shop := range shops {
		if len(shop) == 0 {
			t.Errorf("shop %s did not spawn or is empty", name)
		}
		for idx := range shop {
			if prices[int(idx)] == 0 && (idx < 4111 || idx > 4113) {
				t.Errorf("shop %s still gives item %d away", name, idx)
			}
		}
	}
	// The Armia smiths sell the starter sets and Martin the potions of the droplist.
	// Rapein and Rainy are not on it: they sell the no-requirement sets of the
	// class their old +15 sets were for, plus the Adamantite they already had.
	starter := map[string][]int16{
		"Ferreiro":        {1106, 1118, 1130, 1154, 4016, 1256, 1268, 1280, 1304},
		"Arnod":           {1418, 1421, 1424, 1430, 4016, 1568, 1571, 1574, 1580},
		"Rapein":          {1256, 1268, 1280, 1292, 1304, 1253, 1265, 1277, 1289, 1301, 578},
		"Rainy":           {1568, 1571, 1574, 1577, 1580, 1553, 1556, 1559, 1562, 1565, 578},
		"Aki":             {3322, 3323, 699, 410, 4111, 4112, 4113},
		"Martin of Armia": {3322, 3323, 415, 403, 408, 787, 1728},
	}
	for name, want := range starter {
		if len(shops[name]) != len(want) {
			t.Errorf("shop %s sells %v, want %v", name, shops[name], want)
		}
		for _, idx := range want {
			if !shops[name][idx] {
				t.Errorf("shop %s misses item %d", name, idx)
			}
		}
	}
	for idx := int16(4111); idx <= 4113; idx++ {
		if !shops["Aki"][idx] {
			t.Errorf("Lan House entry %d has no source", idx)
		}
	}
}
