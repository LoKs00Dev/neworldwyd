package grpcsrv

import (
	"context"
	"testing"

	dbv1 "github.com/LoKs00Dev/neworldwyd/api/db/v1"
)

func TestSaveCharacterWithCargoCommitsBoth(t *testing.T) {
	fs := &fakeStore{}
	resp, err := New(fs).SaveCharacter(context.Background(), &dbv1.SaveCharacterRequest{
		AccountId: 1,
		Character: &dbv1.Character{Slot: 2, Coin: 5},
		Cargo:     &dbv1.SaveCargoRequest{CargoCoin: 900, Items: []*dbv1.Item{{Slot: 3, Index: 500}}},
	})
	if err != nil || !resp.GetOk() {
		t.Fatalf("SaveCharacter: ok=%v err=%v", resp.GetOk(), err)
	}
	if fs.savedChar.Coin != 5 || fs.savedCargo.accountID != 1 || fs.savedCargo.coin != 900 || len(fs.savedCargo.items) != 1 || fs.savedCargo.items[0].Index != 500 {
		t.Fatalf("char=%+v cargo=%+v", fs.savedChar, fs.savedCargo)
	}
}
