package content

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LoadBossMobs reads TMsrv/run/boss, the STRUCT_MOB templates of the /gm +create
// command, keyed by lower-cased file name. Files of any other size (the folder
// also holds a stray NPCGener and gameconfig) are skipped.
func LoadBossMobs(dir string) (map[string][]byte, error) {
	root := filepath.Join(dir, "TMsrv", "run", "boss")
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("content: boss mobs: %w", err)
	}
	mobs := make(map[string][]byte, len(entries))
	for _, en := range entries {
		if en.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, en.Name()))
		if err != nil {
			return nil, fmt.Errorf("content: boss mob %s: %w", en.Name(), err)
		}
		if len(b) == BaseMobSize {
			mobs[strings.ToLower(en.Name())] = b
		}
	}
	return mobs, nil
}
