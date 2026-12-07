package kit_test

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The packages stay apart: openvr is SteamVR's logic and knows no UI
// toolkit. Only surface joins the toolkit and OpenVR, and it holds no
// component: those are another module, mygo-md3kit, which neither imports.
func TestPackagesStayApart(t *testing.T) {
	const components = "github.com/SayukiDev/mygo-md3kit"
	banned := map[string][]string{
		"openvr":  {"github.com/egoist/mygo", "github.com/harukizmoe/mayu", components, "github.com/SayukiDev/mygo-ovrkit/surface"},
		"surface": {"github.com/harukizmoe/mayu", "github.com/SayukiDev/openvr-go", components},
	}
	for dir, prefixes := range banned {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: no files (%v)", dir, err)
		}
		for _, file := range files {
			f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range f.Imports {
				path, _ := strconv.Unquote(imp.Path.Value)
				for _, p := range prefixes {
					if path == p || strings.HasPrefix(path, p+"/") {
						t.Errorf("%s imports %s", file, path)
					}
				}
			}
		}
	}
}
