package view

import (
	"image/color"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/store"
)

// Spec "Contrast check": text and muted text on the background and the
// sidebar reach 4.5:1 in both themes.
func TestPaletteContrast(t *testing.T) {
	for _, pal := range []struct {
		name string
		p    Palette
	}{{"light", LightPalette()}, {"dark", DarkPalette()}} {
		th := pal.p.Theme
		for _, c := range []struct {
			what   string
			fg, bg s.Color
		}{
			{"text on background", th.Text, th.Background},
			{"muted on background", th.TextMuted, th.Background},
			{"text on sidebar", th.Text, pal.p.Sidebar},
			{"muted on sidebar", th.TextMuted, pal.p.Sidebar},
			{"text on surface", th.Text, th.Surface},
			{"muted on surface", th.TextMuted, th.Surface},
			{"text on panel", th.Text, pal.p.Panel},
			{"muted on panel", th.TextMuted, pal.p.Panel},
			{"text on selection", th.Text, pal.p.Selected},
			{"muted on selection", th.TextMuted, pal.p.Selected},
			{"uploaded on selection", th.Success, pal.p.Selected},
			{"failed on selection", th.Danger, pal.p.Selected},
		} {
			if r := Contrast(c.fg, c.bg); r < 4.5 {
				t.Errorf("%s %s: %.2f:1", pal.name, c.what, r)
			}
		}
		// White on the accent is for semibold labels: WCAG's 3:1 for
		// large or bold text.
		if r := Contrast(th.AccentText, th.Accent); r < 3 {
			t.Errorf("%s accent label: %.2f:1", pal.name, r)
		}
	}
}

func TestPaletteMetricsAndAccent(t *testing.T) {
	l, d := LightPalette().Theme, DarkPalette().Theme
	if l.Radius != 8 || l.Spacing != 4 || l.InactiveAccent != l.Accent || d.InactiveAccent != d.Accent {
		t.Errorf("metrics %+v", l)
	}
	if l.Accent != s.Hex("#C96442") || d.Accent != s.Hex("#D97757") || l.Dark || !d.Dark {
		t.Error("accent")
	}
	if l.Inverse == (s.Color{}) || d.InverseText == (s.Color{}) {
		t.Error("inverse colors keep toasts warm")
	}
	if r := Contrast(s.Hex("#000000"), s.Hex("#FFFFFF")); r < 20.9 || r > 21.1 {
		t.Errorf("contrast formula: %.2f", r)
	}
}

func TestThemeSource(t *testing.T) {
	for a, want := range map[store.Appearance]mygo.ThemeSource{
		store.AppearanceSystem: mygo.ThemeSystem, store.AppearanceLight: mygo.ThemeLight,
		store.AppearanceDark: mygo.ThemeDark, "": mygo.ThemeSystem,
	} {
		if got := ThemeSource(a); got != want {
			t.Errorf("%q → %q", a, got)
		}
	}
}

func rgba(c s.Color) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }

// Toggling dark changes the rendered background to the dark palette's.
func TestDarkChangesBackground(t *testing.T) {
	view := func() {
		ApplyTheme()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { ui.Text("x") })
	}
	tt := ui.NewTester(view, 200, 120)
	if got := tt.Image().RGBAAt(150, 100); got != rgba(LightPalette().Theme.Background) {
		t.Errorf("light background %v", got)
	}
	tt.SetDark(true)
	tt.Frame()
	if got := tt.Image().RGBAAt(150, 100); got != rgba(DarkPalette().Theme.Background) {
		t.Errorf("dark background %v, want %v", got, rgba(DarkPalette().Theme.Background))
	}
	tt.SetDark(false)
	tt.Frame()
	if got := tt.Image().RGBAAt(150, 100); got != rgba(LightPalette().Theme.Background) {
		t.Errorf("back to light %v", got)
	}
}

// Every embedded icon is declared in icons.go, is on Lucide's 24-unit
// grid, and draws: parsing alone can't tell shapes the renderer leaves out.
func TestIconsDeclaredAndDrawn(t *testing.T) {
	src, err := os.ReadFile("icons.go")
	if err != nil {
		t.Fatal(err)
	}
	paths, err := fs.Glob(iconFiles, "icons/*.svg")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no embedded icons: %v", err)
	}
	pal := LightPalette()
	for _, path := range paths {
		name := strings.TrimSuffix(strings.TrimPrefix(path, "icons/"), ".svg")
		if !strings.Contains(string(src), `lucide("`+name+`")`) {
			t.Errorf("%s is embedded but not declared in icons.go", path)
			continue
		}
		svg := lucide(name)
		if w, h := svg.Size(); w != 24 || h != 24 {
			t.Errorf("%s is %v×%v, want 24×24", name, w, h)
		}
		tt := ui.NewTester(func() {

			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(pal.Theme.Background)).Children(func() {

				ui.Icon(svg).Style(s.Width(24), s.Height(24), s.TextColor(pal.Theme.Text))
			})
		}, 32, 32)
		im, ink := tt.Image(), 0
		tt.Close()
		for i := 0; i < len(im.Pix); i += 4 {
			if im.Pix[i] < 128 {
				ink++
			}
		}
		if ink == 0 {
			t.Errorf("%s draws nothing", name)
		}
	}
}

func TestEntryMenuIcons(t *testing.T) {
	ic := entryMenuIcons()
	for i, m := range []ui.MenuIcon{ic.preview, ic.copy, ic.retry, ic.upload, ic.cancel, ic.open, ic.folder, ic.delete} {
		if m == nil {
			t.Errorf("menu icon %d was not made", i)
		}
	}
}
