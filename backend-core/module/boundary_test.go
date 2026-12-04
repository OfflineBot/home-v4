package module_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The split only holds as long as nothing reaches across it: core knows no
// backend, and the two backends do not know each other. The check walks the
// sources next to this module, and skips a directory that is not there, so a
// core checked out on its own still passes.
func TestBackendsStayApart(t *testing.T) {
	cases := []struct {
		dir       string
		forbidden []string
	}{
		{"..", []string{"home-v4/private", "home-v4/dhbw"}},
		{"../../backend-private", []string{"home-v4/dhbw"}},
		{"../../backend-dhbw", []string{"home-v4/private"}},
	}

	for _, c := range cases {
		if _, err := os.Stat(c.dir); os.IsNotExist(err) {
			continue
		}

		err := filepath.WalkDir(c.dir, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}

			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}

			for _, imported := range file.Imports {
				name := strings.Trim(imported.Path.Value, `"`)
				for _, deny := range c.forbidden {
					if strings.HasPrefix(name, deny) {
						t.Errorf("%s imports %s", path, name)
					}
				}
			}

			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", c.dir, err)
		}
	}
}
