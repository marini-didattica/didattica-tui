package runner

import (
	"os"
	"path/filepath"
	"testing"

	"didattica-tui/internal/config"
)

// Run with DIDATTICA_TUI_INTEGRATION=1 to compile a real correction stub.
func TestPrepareCorrectionWithFakeZathura(t *testing.T) {
	if os.Getenv("DIDATTICA_TUI_INTEGRATION") == "" {
		t.Skip("set DIDATTICA_TUI_INTEGRATION=1 to run against ../../../materiale")
	}

	root, err := filepath.Abs("../../../materiale")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "typst-components", "src", "lib.typ")); err != nil {
		t.Skip(err)
	}

	cfg := config.Default()
	cfg.Zathura = "true"
	cfg.CacheDir = ".didattica-tui"
	r := New(cfg, root)
	defer r.Close()

	source := `#import "/typst-components/src/lib.typ": render-correction

#render-correction("/content/raw/private/admin/corrections/2c/prova-1/correzioni/mezzena-nicolò.json")
`
	prepared, err := r.Prepare(
		"integration/2c/prova-1/mezzena-nicolò",
		source,
		"correzione.typ",
		"correzione.pdf",
	)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(prepared.PDF)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("empty PDF")
	}

	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join(root, ".didattica-tui", "entries", "integration"))
	})
}
