package health

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// A stale version here makes /ready fail forever and blocks deployments.
func TestExpectedMigrationVersionIsLatest(t *testing.T) {
	files, err := filepath.Glob("../../../migrations/*.up.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("no migrations found: %v", err)
	}

	latest := 0
	seen := make(map[int]string, len(files))
	for _, file := range files {
		name := filepath.Base(file)
		version, err := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if other, ok := seen[version]; ok {
			t.Fatalf("migration %d used twice: %s and %s", version, other, name)
		}
		seen[version] = name
		latest = max(latest, version)
	}

	if latest != expectedMigrationVersion {
		t.Fatalf("newest migration is %d but /ready expects %d", latest, expectedMigrationVersion)
	}
}
