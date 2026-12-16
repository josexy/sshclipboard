package view

import (
	"errors"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/core"
	"github.com/josexy/sshclipboard/internal/naming"
	"github.com/josexy/sshclipboard/internal/store"
	"github.com/josexy/sshclipboard/locales"
)

// Drafts outlive the page so visiting Activity doesn't discard an edit.
type namingVM struct{ edits [3]*namingEdit }
type namingEdit struct {
	template                  *ui.Signal[string]
	lower, underscores, saved *ui.Signal[bool]
	err                       *ui.Signal[string]
}

func (a *App) namingPage() {
	t := s.Palette
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		Heading(locales.NamingTitle(), 24).Style(s.Grow(1))
		open := ui.NewSignal(false)
		anchor := button(iconBraces, locales.Tokens()).OnClick(func() { open.Set(!open.Peek()) })
		ui.Popover(anchor, open, func(ui.Element) { ui.Text(locales.TokensHelp()).Style(s.MaxWidth(420)) })
	})
	ui.Text(locales.NamingIntro()).Style(s.TextColor(t.TextMuted))
	for i, kind := range store.Kinds {
		if a.naming.edits[i] == nil {
			n := a.state.Peek().NamingOf(kind)
			a.naming.edits[i] = &namingEdit{
				template: ui.NewSignal(n.Template), lower: ui.NewSignal(n.Lowercase), underscores: ui.NewSignal(n.SpacesToUnderscore),
				saved: ui.NewSignal(false), err: ui.NewSignal(""),
			}
		}
		a.namingForm(kind, a.naming.edits[i])
	}
}

func (a *App) namingForm(kind store.Kind, ed *namingEdit) {
	title, t := kindLabel(kind), s.Palette
	type parsed struct {
		template *naming.Template
		message  string
	}
	validated := ui.NewMemo(func() parsed {
		tm, err := naming.Parse(ed.template.Get())
		return parsed{tm, ErrorText(err)}
	})
	invalid := func() bool { return validated.Get().message != "" }
	changed := func() { ed.saved.Set(false); ed.err.Set("") }
	preview := func() string {
		p := validated.Get()
		if p.template == nil {
			return ""
		}
		profile, host := "", ""
		if active := a.state.Get().Active; active != nil {
			profile, host = active.Name, active.Host
		}
		name := naming.RenderName(p.template, naming.SampleVars(string(kind), profile, host, a.plat.Now()),
			naming.Transforms{Lowercase: ed.lower.Get(), SpacesToUnderscore: ed.underscores.Get()})
		return locales.Preview(name)
	}
	draft := func() store.Naming {
		return store.Naming{Kind: kind, Template: ed.template.Peek(), Lowercase: ed.lower.Peek(), SpacesToUnderscore: ed.underscores.Peek()}
	}
	ui.Column().Style(s.Gap(8), s.Padding(14), s.Radius(panelRadius), s.Background(t.Surface)).Role(ui.RoleGroup).Label(title).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			icon(kindIcon(kind)).Style(s.TextColor(t.Accent))
			ui.Text(title).Style(s.FontWeight(s.Bold))
		})
		ui.Field(locales.FieldTemplate(), func() {
			ui.TextInput(ed.template).OnChange(changed).Style(s.Width(360)).Label(title + " " + locales.FieldTemplate())
		}).Error(func() string {
			if invalid() {
				return validated.Get().message
			}
			return ed.err.Get()
		})
		ui.Show(func() bool { return !invalid() }, func() {
			ui.Text(preview).Style(s.TextColor(t.TextMuted)).Role(ui.RoleStatus)
		})
		ui.Row().Style(s.Gap(16), s.Align(s.Center)).Children(func() {
			ui.Checkbox(ed.lower, locales.Lowercase()).Label(locales.Lowercase() + ": " + title).OnChange(changed)
			ui.Checkbox(ed.underscores, locales.SpacesToUnderscore()).Label(locales.SpacesToUnderscore() + ": " + title).OnChange(changed)
			ui.Spacer()
			ui.Show(ed.saved, func() { iconText(iconCheck, locales.Saved(), t.Success) })
			button(iconSave, locales.Save()).Label(locales.Save() + ": " + title).Disabled(invalid).OnClick(func() {
				n := draft()
				a.ctrl.SaveNaming(n, func(err error) {
					if n != draft() {
						return
					}
					var fe core.FieldErrors
					switch {
					case errors.As(err, &fe):
						ed.err.Set(ErrorText(fe["template"]))
					case err != nil:
						ed.err.Set(locales.SomethingWrong(err.Error()))
					default:
						ed.err.Set("")
						ed.saved.Set(true)
					}
				})
			})
		})
	})
}
