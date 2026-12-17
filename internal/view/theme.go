package view

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Palette is the app's warm-neutral palette for one appearance: a theme
// for the widgets, and the colors the theme has no field for.
type Palette struct {
	Theme    *ui.Theme
	Sidebar  s.Color
	Panel    s.Color
	Selected s.Color
}

// LightPalette returns the light palette: a warm off-white background and
// a terracotta accent.
func LightPalette() Palette {
	t := ui.LightTheme()
	t.Background = s.Hex("#FAF9F5")
	t.Surface = s.Hex("#F5F4EF")
	t.SurfaceHover = s.Hex("#EEECE5")
	t.SurfacePressed = s.Hex("#E4E1D8")
	t.Border = s.Hex("#E1DED3")
	t.Text = s.Hex("#1F1E1D")
	t.TextMuted = s.Hex("#5F5E58")
	t.Accent = s.Hex("#C96442")
	t.AccentHover = s.Hex("#B5583A")
	t.AccentPressed = s.Hex("#A04D33")
	t.AccentText = s.Hex("#FFFFFF")
	t.Danger = s.Hex("#B83A2E")
	t.Warning = s.Hex("#B7791F")
	t.Success = s.Hex("#306E40")
	t.Selection = s.RGBA(201, 100, 66, 0.25)
	t.Focus = s.RGBA(201, 100, 66, 0.6)
	t.Inverse = s.Hex("#30302E")
	t.InverseText = s.Hex("#F5F4EE")
	finish(t)
	return Palette{Theme: t, Sidebar: s.Hex("#F2F0E9"), Panel: s.Hex("#FFFFFF"), Selected: s.Hex("#F8E4DA")}
}

// DarkPalette returns the dark palette: a warm charcoal background and the
// same terracotta family.
func DarkPalette() Palette {
	t := ui.DarkTheme()
	t.Background = s.Hex("#262624")
	t.Surface = s.Hex("#30302E")
	t.SurfaceHover = s.Hex("#3A3A37")
	t.SurfacePressed = s.Hex("#44443F")
	t.Border = s.Hex("#3E3E3A")
	t.Text = s.Hex("#F5F4EE")
	t.TextMuted = s.Hex("#BCBAB0")
	t.Accent = s.Hex("#D97757")
	t.AccentHover = s.Hex("#E08A6D")
	t.AccentPressed = s.Hex("#C96442")
	t.AccentText = s.Hex("#FFFFFF")
	t.Danger = s.Hex("#FF9083")
	t.Warning = s.Hex("#D9A441")
	t.Success = s.Hex("#86C89A")
	t.Selection = s.RGBA(217, 119, 87, 0.35)
	t.Focus = s.RGBA(224, 138, 109, 0.65)
	t.Inverse = s.Hex("#F0EEE6")
	t.InverseText = s.Hex("#1F1E1D")
	finish(t)
	return Palette{Theme: t, Sidebar: s.Hex("#1F1E1D"), Panel: s.Hex("#2B2B29"), Selected: s.Hex("#4D362D")}
}

const panelRadius = 8

var (
	panelColor    = s.LightDark(LightPalette().Panel, DarkPalette().Panel)
	selectedColor = s.LightDark(LightPalette().Selected, DarkPalette().Selected)
	panelStyle    = s.Of(s.Background(panelColor), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(panelRadius))
)

func finish(t *ui.Theme) {
	t.Radius = panelRadius
	t.Spacing = 4
	t.InactiveAccent = t.Accent // keep the terracotta in inactive windows
}

// PaletteFor returns the palette of an appearance.
func PaletteFor(dark bool) Palette {
	if dark {
		return DarkPalette()
	}
	return LightPalette()
}

// ApplyTheme follows the window's appearance, text size and contrast,
// keeping the app's own accent in both themes.
func ApplyTheme() {
	c := ui.Current()
	light, dark := LightPalette(), DarkPalette()
	ui.Watch(c.Preferences, func(p ui.Preferences, _ ui.Preferences) {
		p.Accent = s.Color{}
		c.SetThemes(light.Theme.WithPreferences(p), dark.Theme.WithPreferences(p))
	})
}

// Heading uses the system face for both Latin and Chinese text.
func Heading[V ui.StringValue](text V, size float32) ui.Element {
	return ui.Text(text).Style(s.FontSize(size), s.FontWeight(600)).Role(ui.RoleHeading)
}

// Luminance returns a color's WCAG relative luminance.
func Luminance(col s.Color) float64 {
	ch := func(v uint8) float64 {
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(col.R) + 0.7152*ch(col.G) + 0.0722*ch(col.B)
}

// Contrast returns the WCAG contrast ratio of two opaque colors.
func Contrast(a, b s.Color) float64 {
	la, lb := Luminance(a), Luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}
