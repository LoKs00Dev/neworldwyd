package protocol

// CreateItemSize is the MSG_CreateItem body (Basedef.h:1957) without the header.
// The struct sits outside pack(1), so the four trailing bytes are padded to a
// 4-byte boundary: 18 bytes of fields + 2 of padding.
const CreateItemSize = 20

// CreateItemData is one ground item or world object (gate, city flag) entering a
// client's view. ItemID is the ground id + 10000 (GroundItemIDOffset).
type CreateItemData struct {
	GridX, GridY uint16
	ItemID       uint16
	Item         SelItem
	Rotate       uint8
	State        uint8
	Height       uint8 // unsigned char on the wire: the legacy -204 travels as 52
	Create       uint8
}

// EncodeCreateItemBody encodes the MSG_CreateItem body; send it with HEADER.ID
// IDScene (ESCENE_FIELD, GetFunc.cpp:1323).
// Legacy: SendCreateItem (SendFunc.cpp:428-439).
func EncodeCreateItemBody(m CreateItemData) []byte {
	b := make([]byte, CreateItemSize)
	le.PutUint16(b[0:], m.GridX)
	le.PutUint16(b[2:], m.GridY)
	le.PutUint16(b[4:], m.ItemID)
	writeSelItem(b[6:], m.Item)
	b[14], b[15], b[16], b[17] = m.Rotate, m.State, m.Height, m.Create
	return b
}
