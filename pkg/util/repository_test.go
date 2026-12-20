package util_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/muhlba91/github-infrastructure/pkg/util"
)

func TestParseRepositoriesFromFiles(t *testing.T) {
	tests := map[string]struct {
		content string
		wantErr bool
	}{
		"known keys":         {"name: repo\naccessPermissions:\n  google:\n    project: id\n", false},
		"empty file":         {"", true},
		"no name":            {"description: text\n", true},
		"empty block":        {"name: repo\naccessPermissions:\n  google:\n    # project: id\n", true},
		"further document":   {"name: repo\n---\naccessPermissions:\n  tailscale: true\n", true},
		"leading marker":     {"---\nname: repo\n", false},
		"unknown block":      {"name: repo\naccessPermissions:\n  gogle:\n    project: id\n", true},
		"unknown nested key": {"name: repo\naccessPermissions:\n  google:\n    projct: id\n", true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "repo.yml"), []byte(test.content), 0o600); err != nil {
				t.Fatal(err)
			}

			_, err := util.ParseRepositoriesFromFiles(dir)
			if (err != nil) != test.wantErr {
				t.Errorf("error = %v, want error %v", err, test.wantErr)
			}
		})
	}
}

func TestParseRepositoriesFromFiles_Assets(t *testing.T) {
	if _, err := util.ParseRepositoriesFromFiles("../../assets/repositories"); err != nil {
		t.Errorf("error = %v, want the repository configurations to parse", err)
	}
}
