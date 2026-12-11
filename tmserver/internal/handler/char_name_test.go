package handler

import "testing"

// Names that are chat commands or Windows devices are refused (DBSrv/CFileDB.cpp).
func TestValidCharNameReserved(t *testing.T) {
	for _, name := range []string{"KING", "king", "Kingdom", "gritar", "Relo", "COM1", "com9", "LPT0"} {
		if validCharName(name) {
			t.Errorf("validCharName(%q) = true, want false", name)
		}
	}
	for _, name := range []string{"Kingo", "COM", "COM10", "Relox", "Hero"} {
		if !validCharName(name) {
			t.Errorf("validCharName(%q) = false, want true", name)
		}
	}
}

// Names that pass for the server team are refused (user request).
func TestValidCharNameStaff(t *testing.T) {
	for _, name := range []string{"GM", "gm_Joao", "GMKarl", "Adm", "ADM01", "SuperAdmin", "Joao_GM", "Ana-gm", "Mod", "Suporte", "xStaffx", "Sistema"} {
		if validCharName(name) {
			t.Errorf("validCharName(%q) = true, want false", name)
		}
	}
	for _, name := range []string{"Sigma", "Modric", "Devon", "Madmax", "Serverino"} {
		if !validCharName(name) {
			t.Errorf("validCharName(%q) = false, want true", name)
		}
	}
}
