package sailversion

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestMinimum(t *testing.T) {
	old := Version
	defer func() { Version = old }()
	Version = "1.10.2"
	for _, s := range []string{"", ">=1.10.2", ">=1.9.9", ">=0.11.0"} {
		if err := Check(s); err != nil {
			t.Error(err)
		}
	}
	for _, s := range []string{">=1.10.3", ">=2.0.0", ">=1.11.0"} {
		var mismatch *Incompatible
		if !errors.As(Check(s), &mismatch) || mismatch.URL != Releases {
			t.Error(s)
		}
	}
	for _, s := range []string{"1.0", ">=01.1.0", "1.2.3", "latest"} {
		if Check(s) == nil {
			t.Error(s)
		}
	}
}

func TestRefuseBeforeOpening(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"schema.yaml": "{}", "app.yaml": "ui: {sail: {version: 1, requires: '>=99999.0.0'}}"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var incompatible *Incompatible
	if !errors.As(Server(t.Context(), dir), &incompatible) {
		t.Fatal("server ignored runtime requirement")
	}
	if _, err := os.Stat(filepath.Join(dir, ".rela")); !os.IsNotExist(err) {
		t.Fatal("project initialized during preflight")
	}
}
