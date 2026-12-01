package app

import (
	"path/filepath"
	"testing"
)

func TestOwnershipDirectoryOverride(t *testing.T) {
	t.Setenv("DISCORD_TOKEN", "example-token")
	t.Setenv("KITSUNE_OWNERSHIP_DIR", "  "+filepath.Join(t.TempDir(), "ownership")+"  ")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(cfg.ownershipDir) != "ownership" {
		t.Fatalf("unexpected ownership directory %q", cfg.ownershipDir)
	}
}
