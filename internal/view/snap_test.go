package view

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// TestSnapshots writes the pages as PNGs when SNAPSHOT_DIR is set, to look
// at the layout.
func TestSnapshots(t *testing.T) {
	dir := os.Getenv("SNAPSHOT_DIR")
	if dir == "" {
		t.Skip("set SNAPSHOT_DIR to write snapshots")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, img image.Image) {
		t.Helper()
		out, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(out, img); err != nil {
			out.Close()
			t.Fatal(err)
		}
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}
	}
	for _, dark := range []bool{false, true} {
		f := newFake()
		_, tt := newTester(t, f)
		if dark {
			tt.SetDark(true)
		}
		for _, page := range []string{"Activity", "Servers", "Rules", "Naming", "Settings"} {
			click(t, tt, page)
			if page == "Servers" {
				click(t, tt, "prod-box")
			}
			if page == "Activity" {
				click(t, tt, "image.png")
			}
			name := page
			if dark {
				name += "-dark"
			}
			save(name, tt.Image())
			if page == "Rules" && !dark {
				click(t, tt, "Edit: Skip large files")
				save("RuleDialog", tt.Image())
				click(t, tt, "Cancel")
			}
		}
	}
}
