package view

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// formSection keeps a visible heading and an accessible group around its fields.
func formSection(svg *ui.SVG, title string, fields func()) ui.Element {
	return ui.Column().Style(s.Gap(10)).Role(ui.RoleGroup).Label(title).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Margin(0, 0, 4, 0)).Children(func() {
			icon(svg).Style(s.TextColor(s.Palette.Accent))
			Heading(title, 16)
		})
		fields()
	})
}

// leftAlignedField keeps the label beside its control, help and errors.
func leftAlignedField(labelWidth float32, label string, control func()) *ui.FieldElement {
	f := leftAlignedGroup(labelWidth, label, control)
	// Field copies a plain label to unnamed controls. Bind the accessible
	// name as well so it keeps following the displayed translation.
	if c := f.Control(); c.Valid() {
		c.Label(label)
	}
	return f
}

// Groups have controls with individual accessible names.
func leftAlignedGroup(labelWidth float32, label string, control func()) *ui.FieldElement {
	return ui.Field(label, control).Style(s.Columns(s.Tracks(s.Fixed(labelWidth), s.Fr(1))), s.GapX(12), s.Align(s.Baseline))
}

// selectNamed keeps stable values in drafts. Only the option labels follow
// the current language, including while the menu is open.
func selectNamed[T ~string](v *ui.Signal[string], name func(T) string, choices ...T) ui.Element {
	keys := make([]string, len(choices))
	for i, c := range choices {
		keys[i] = string(c)
	}
	return ui.SelectNamed(v, keys, func(key string) string { return name(T(key)) })
}

// follow seeds an editable control and follows changes from the controller.
// OnChange only runs for user input, so syncing never sends a command.
func follow[T comparable](read func() T) *ui.Signal[T] {
	var zero T
	value := ui.NewSignal(zero)
	ui.Watch(read, func(v, _ T) { value.Set(v) })
	return value
}
