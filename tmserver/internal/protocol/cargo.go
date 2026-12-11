package protocol

// Cargo (account warehouse) wire helpers. Deposit (0x0388) and Withdraw (0x0387)
// are decoded with StandardParm (Parm = gold amount); the item-slot updates the
// client shows for the vault reuse EncodeSendItemBody with ItemPlaceCargo. The
// cargo gold (0x0339) is a MSG_STANDARDPARM too (SendCargoCoin, SendFunc.cpp:1341).
