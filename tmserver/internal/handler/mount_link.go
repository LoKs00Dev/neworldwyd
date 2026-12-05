package handler

import "github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"

// linkMountHP copies a summoned baby mount's HP back to the owner's mount item
// (LinkMountHp, Server.cpp:4678-4716). At 0 the item is a dead mount.
func (d *Dispatcher) linkMountHP(w *world.World, pet *world.Entity) {
	if world.IsPlayer(pet.ID) || pet.Clan != summonClan {
		return
	}
	face := int(pet.EquipVisual[0])
	if face < babyMountFaceLo || face >= babyMountFaceHi || !world.IsPlayer(pet.Summoner) {
		return
	}
	owner, s := w.Entity(pet.Summoner), w.Session(pet.Summoner)
	if owner == nil || s == nil || s.Mode != world.UserPlay {
		return
	}
	mount := &owner.Equip[mountEquipSlot]
	if int(mount.Index)-babyMountLo != face-babyMountFaceLo || int32(mountHP(*mount)) == pet.HP {
		return
	}
	setMountHP(mount, int16(pet.HP))
	d.sendSlot(w, s, world.ItemPlaceEquip, mountEquipSlot, *mount)
}
