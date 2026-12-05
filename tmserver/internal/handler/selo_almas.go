package handler

import (
	"context"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/world"
)

// Selo das Almas: a Sub-Celestial is sealed into a capsule (Vol 206 with an
// empty EF[0], _MSG_UseItem.cpp:5788-5815) and the account receives the sealed
// item 3443, whose EF 59 pairs carry the capsule id (hi, lo). Using the sealed
// item (_MSG_PutoutSeal.cpp) restores the character, under a new name, into an
// empty slot of whichever account holds it. Each step is one dbServer
// transaction; the capsule itself lives in the capsule table.
const (
	volSeloAlmas  = 206
	seloAlmasItem = 3443
	maxCapsuleID  = 65535
)

// Language.txt 430/498 (Windows-1252 bytes).
const (
	cantUseID    = "Este nome n\xe3o est\xe1 dispon\xedvel para uso." // _NN_CANT_USE_ID
	god2CharOnly = "Somente personagem Celestial."                    // _NN_GOD2CHARONLY_
)

// useSeloAlmas seals the playing Sub-Celestial. The seal is consumed in memory
// before the call (UserWaitDB suppresses the close-save, and a failure restores
// it); on success the session returns to character selection with the refreshed
// list, like the legacy CharLogOut + _MSG_DBCNFDeleteCharacter. The sealed item
// is mailed through delivery_queue and arrives at the next account login (the
// legacy ImportItem drop was also asynchronous).
//
// Differences: a Vol 206 item whose EF[0] is set resyncs the slot (the legacy
// returned silently), and a failed seal keeps the item.
func (d *Dispatcher) useSeloAlmas(w *world.World, s *world.Session, e *world.Entity, src int) {
	if e.Carry[src].Effects[0].Effect != 0 {
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
		return
	}
	if e.ClassMaster != classMasterSCelestial {
		d.sendClientMessage(w, s, god2CharOnly)
		d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
		return
	}
	orig := e.Carry[src]
	consumeOneItem(&e.Carry[src])
	consumed := e.Carry[src]
	save := w.CharacterSaveFor(s, e)
	accID, name := s.AccountID, e.Name
	p := w.Persistence()
	s.Mode = world.UserWaitDB
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	turn := w.SaveTurn(s.AccountID)
	w.Go(s, func() func(*world.World, *world.Session) {
		var id int32
		var ok bool
		var err error
		turn(func() { id, ok, err = p.PutInCapsule(context.Background(), save) })
		var chars []world.CharSummary
		var lerr error
		if err == nil && ok {
			chars, lerr = p.ListCharacters(context.Background(), accID)
		}
		return func(w *world.World, s *world.Session) {
			if err != nil || !ok {
				s.Mode = world.UserPlay
				d.log.Warn("selo das almas: seal failed", "conn", s.Conn, "name", name, "ok", ok, "err", err)
				if e.Carry[src] == consumed {
					e.Carry[src] = orig
				}
				d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
				d.notify(w, s, NoticeDBError)
				return
			}
			d.log.Info("selo das almas: sealed", "conn", s.Conn, "account", accID, "name", name, "capsule", id)
			d.returnPersistedCharacterToSelection(w, s, func(w *world.World, s *world.Session) {
				if lerr != nil {
					d.log.Warn("selo das almas: list after seal failed", "conn", s.Conn, "err", lerr)
					return
				}
				w.SendTo(s, protocol.Header{Type: protocol.MsgCNFDeleteCharacter, ID: protocol.IDNewCharacter},
					protocol.EncodeCNFNewCharacterBody(d.selCharsFrom(chars)))
			})
		}
	})
}

// putoutSeal handles _MSG_PutoutSeal (0x03CC): restore the capsule carried by a
// sealed 3443 as a new character named MobName. The caller's save (seal
// consumed) and the restore commit together. On success the session returns to
// character selection with the new list (_MSG_DBCNFNewCharacter); on failure it
// stays in game with the seal back and the legacy notice.
//
// Difference: only a carry seal is accepted (the legacy also read the cargo,
// which the tmServer owns in memory and would have to save in the same call).
func (d *Dispatcher) putoutSeal(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	var m protocol.MsgPutoutSealBody
	if err := m.Decode(payload); err != nil || s.Mode != world.UserPlay {
		return
	}
	e := w.Entity(s.Conn)
	if e == nil || e.HP <= 0 {
		return
	}
	if s.Trade.Active {
		d.removeTrade(w, s)
		return
	}
	src := int(m.SourPos)
	if m.SourType != world.ItemPlaceCarry || src < 0 || src >= world.MaxCarry {
		return
	}
	it := e.Carry[src]
	if it.Index != seloAlmasItem || it.Effects[0].Effect == 0 {
		d.log.Warn("putout seal: not a sealed 3443", "conn", s.Conn, "index", it.Index)
		return
	}
	name := cstr(m.MobName[:])
	if !validCharName(name) {
		d.sendSlot(w, s, world.ItemPlaceCarry, src, it)
		return
	}
	id := int32(it.Effects[0].Value)*256 + int32(it.Effects[1].Value)
	e.Carry[src] = world.Item{}
	save := w.CharacterSaveFor(s, e)
	accID := s.AccountID
	p := w.Persistence()
	s.Mode = world.UserWaitDB
	d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
	turn := w.SaveTurn(s.AccountID)
	w.Go(s, func() func(*world.World, *world.Session) {
		var res world.OutCapsuleResult
		var err error
		turn(func() { res, err = p.OutCapsule(context.Background(), save, id, name) })
		var chars []world.CharSummary
		var lerr error
		if err == nil && res == world.OutCapsuleOK {
			chars, lerr = p.ListCharacters(context.Background(), accID)
		}
		return func(w *world.World, s *world.Session) {
			if err != nil || res != world.OutCapsuleOK {
				s.Mode = world.UserPlay
				d.log.Warn("putout seal failed", "conn", s.Conn, "capsule", id, "name", name, "result", res, "err", err)
				if e.Carry[src].Empty() {
					e.Carry[src] = it
				}
				d.sendSlot(w, s, world.ItemPlaceCarry, src, e.Carry[src])
				switch {
				case err != nil:
					d.notify(w, s, NoticeDBError)
				case res == world.OutCapsuleNoSlot:
					d.notify(w, s, NoticeNoEmptySlot)
				case res == world.OutCapsuleNameTaken:
					d.sendClientMessage(w, s, cantUseID)
				}
				return
			}
			d.log.Info("putout seal: restored", "conn", s.Conn, "account", accID, "capsule", id, "name", name)
			d.returnPersistedCharacterToSelection(w, s, func(w *world.World, s *world.Session) {
				if lerr != nil {
					d.log.Warn("putout seal: list after restore failed", "conn", s.Conn, "err", lerr)
					return
				}
				w.SendTo(s, protocol.Header{Type: protocol.MsgCNFNewCharacter, ID: protocol.IDNewCharacter},
					protocol.EncodeCNFNewCharacterBody(d.selCharsFrom(chars)))
			})
		}
	})
}

// capsuleInfo handles _MSG_CapsuleInfo (0x02CD, _MSG_CapsuleInfo.cpp): Parm is a
// capsule id; the reply is MSG_CNFDBCapsuleInfo, the sealed item's tooltip. An
// unknown capsule gets no reply, as in the legacy DBSrv.
func (d *Dispatcher) capsuleInfo(w *world.World, s *world.Session, _ protocol.Header, payload []byte) {
	id, ok := protocol.StandardParm(payload)
	if !ok || s.AccountID == 0 || id <= 0 || id > maxCapsuleID {
		return
	}
	p := w.Persistence()
	w.Go(s, func() func(*world.World, *world.Session) {
		info, found, err := p.CapsuleInfo(context.Background(), id)
		if err != nil || !found {
			if err != nil {
				d.log.Warn("capsule info failed", "conn", s.Conn, "capsule", id, "err", err)
			}
			return nil
		}
		return func(w *world.World, s *world.Session) {
			w.Send(s, protocol.MsgCNFDBCapsuleInfo, protocol.EncodeCNFDBCapsuleInfoBody(id, [14]int32{
				info.MortalClass, info.ClassCele, info.SubClass, info.LevelCele, info.LevelSub,
				info.Str, info.Int, info.Dex, info.Con, info.ScoreBonus, info.SkillPoint,
				info.ArchQuest, info.CelestialQuest, info.ArcanaQuest,
			}))
		}
	})
}
