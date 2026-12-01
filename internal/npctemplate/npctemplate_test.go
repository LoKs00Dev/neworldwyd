package npctemplate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LoKs00Dev/neworldwyd/internal/savefmt"
)

// requireDistinctNames skips a test whose fixture needs both a and b as separate
// files in dir, which a case-insensitive or trailing-dot-stripping filesystem
// (Windows, default macOS) cannot hold: writing b would overwrite a. The
// production target is Linux, where these cases run.
func requireDistinctNames(t *testing.T, dir, a, b string) {
	t.Helper()
	probe := filepath.Join(dir, ".probe-"+a)
	if err := os.WriteFile(probe, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(probe) }() // best-effort cleanup of the probe
	if _, err := os.Stat(filepath.Join(dir, ".probe-"+b)); err == nil {
		t.Skipf("filesystem cannot hold both %q and %q as separate files", a, b)
	}
}

func TestResolveExactName(t *testing.T) {
	dir := makeNPCDir(t)
	requireDistinctNames(t, dir, "Chefe_Treina.", "Chefe_Treina")
	writeTemplate(t, dir, "Chefe_Treina.", Size)
	writeTemplate(t, dir, "Chefe_Treina", Size)

	res, err := Resolve(dir, "Chefe_Treina.")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if res.Name != "Chefe_Treina." {
		t.Fatalf("resolved %q, want exact file", res.Name)
	}
}

func TestResolveTrimsLegacyTrailingDot(t *testing.T) {
	dir := makeNPCDir(t)
	writeTemplate(t, dir, "Chefe_Treina", Size)

	res, err := Resolve(dir, "Chefe_Treina.")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if res.Name != "Chefe_Treina" {
		t.Fatalf("resolved %q, want Chefe_Treina", res.Name)
	}
}

func TestResolveCaseInsensitive(t *testing.T) {
	dir := makeNPCDir(t)
	writeTemplate(t, dir, "reiners", Size)

	res, err := Resolve(dir, "Reiners")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if res.Name != "reiners" {
		t.Fatalf("resolved %q, want reiners", res.Name)
	}
}

func TestResolveAmbiguousLegacyName(t *testing.T) {
	dir := makeNPCDir(t)
	requireDistinctNames(t, dir, "Reiners", "reiners")
	writeTemplate(t, dir, "Reiners", Size)
	writeTemplate(t, dir, "reiners", Size)

	if _, err := Resolve(dir, "REINERS"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("Resolve ambiguous err = %v, want ambiguity", err)
	}
}

func TestResolveRejectsPathTraversal(t *testing.T) {
	dir := makeNPCDir(t)
	for _, name := range []string{"../Chefe_Treina", `..\Chefe_Treina`, "npc/Chefe_Treina"} {
		if _, err := Resolve(dir, name); err == nil || !strings.Contains(err.Error(), "invalid template name") {
			t.Fatalf("Resolve(%q) err = %v, want invalid template name", name, err)
		}
	}
}

func TestLoadRejectsWrongSize(t *testing.T) {
	dir := makeNPCDir(t)
	writeTemplate(t, dir, "Broken", Size-1)

	if _, _, err := Load(dir, "Broken"); err == nil || !strings.Contains(err.Error(), "not a known STRUCT_MOB layout") {
		t.Fatalf("Load err = %v, want size error", err)
	}
}

// TestLoadNormalizesLegacyLayouts is the loader contract that keeps the legacy
// 756/920-byte templates out of the runtime: whatever the file size, callers
// get one canonical Size-byte blob plus the layout it came from.
func TestLoadNormalizesLegacyLayouts(t *testing.T) {
	tests := []struct {
		name string
		size int
		want savefmt.MobVersion
	}{
		{"Canonical", Size, savefmt.MobVersionCurrent},
		{"Legacy", savefmt.MobSizeLegacy756, savefmt.MobVersionLegacy756},
		{"LegacyPadded", savefmt.MobSizeLegacy756Padded, savefmt.MobVersionLegacy756Padded},
	}
	dir := makeNPCDir(t)
	for _, tt := range tests {
		writeTemplate(t, dir, tt.name, tt.size)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, res, err := Load(dir, tt.name)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if len(b) != Size {
				t.Errorf("len = %d, want %d", len(b), Size)
			}
			if res.Version != tt.want {
				t.Errorf("Version = %v, want %v", res.Version, tt.want)
			}
		})
	}
}

func makeNPCDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "TMsrv", "run", "npc"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeTemplate(t *testing.T, contentDir, name string, size int) {
	t.Helper()
	path := filepath.Join(contentDir, "TMsrv", "run", "npc", name)
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}
