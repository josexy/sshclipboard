package view

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Palette is the app's warm-neutral palette for one appearance: a theme
// for the widgets, and the colors the theme has no field for.
type Palette struct {
	Theme   *ui.Theme
	Sidebar s.Color
}

// HeadingFont is the serif face of headings; Georgia ships with Windows.
const HeadingFont = "Georgia, serif"

// LightPalette returns the light palette: a warm off-white background and
// a terracotta accent.
func LightPalette() Palette {
	t := ui.LightTheme()
	t.Background = s.Hex("#FAF9F5")
	t.Surface = s.Hex("#F0EEE6")
	t.SurfaceHover = s.Hex("#E8E5DA")
	t.SurfacePressed = s.Hex("#DEDACD")
	t.Border = s.Hex("#E1DED3")
	t.Text = s.Hex("#1F1E1D")
	t.TextMuted = s.Hex("#5F5E58")
	t.Accent = s.Hex("#C96442")
	t.AccentHover = s.Hex("#B5583A")
	t.AccentPressed = s.Hex("#A04D33")
	t.AccentText = s.Hex("#FFFFFF")
	t.Danger = s.Hex("#B83A2E")
	t.Warning = s.Hex("#B7791F")
	t.Success = s.Hex("#3F7D4E")
	t.Selection = s.RGBA(201, 100, 66, 0.25)
	t.Focus = s.RGBA(201, 100, 66, 0.6)
	t.Inverse = s.Hex("#30302E")
	t.InverseText = s.Hex("#F5F4EE")
	finish(t)
	return Palette{Theme: t, Sidebar: s.Hex("#F3F1EA")}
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
	t.TextMuted = s.Hex("#A8A69C")
	t.Accent = s.Hex("#D97757")
	t.AccentHover = s.Hex("#E08A6D")
	t.AccentPressed = s.Hex("#C96442")
	t.AccentText = s.Hex("#FFFFFF")
	t.Danger = s.Hex("#E5675A")
	t.Warning = s.Hex("#D9A441")
	t.Success = s.Hex("#6FB383")
	t.Selection = s.RGBA(217, 119, 87, 0.35)
	t.Focus = s.RGBA(224, 138, 109, 0.65)
	t.Inverse = s.Hex("#F0EEE6")
	t.InverseText = s.Hex("#1F1E1D")
	finish(t)
	return Palette{Theme: t, Sidebar: s.Hex("#1F1E1D")}
}

const panelRadius = 8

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

// Heading draws a heading in the serif face.
func Heading[V ui.StringValue](text V, size float32) ui.Element {
	return ui.Text(text).Style(s.Font(HeadingFont), s.FontSize(size), s.FontWeight(600)).Role(ui.RoleHeading)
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
