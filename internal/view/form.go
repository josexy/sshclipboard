package view

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// leftAlignedField keeps the label beside its control, help and errors.
func leftAlignedField(labelWidth float32, label string, control func()) *ui.FieldElement {
	return ui.Field(label, control).Style(s.Columns(s.Tracks(s.Fixed(labelWidth), s.Fr(1))), s.GapX(12), s.Align(s.Baseline))
}

// follow seeds an editable control and follows changes from the controller.
// OnChange only runs for user input, so syncing never sends a command.
func follow[T comparable](read func() T) *ui.Signal[T] {
	var zero T
	value := ui.NewSignal(zero)
	ui.Watch(read, func(v, _ T) { value.Set(v) })
	return value
}
