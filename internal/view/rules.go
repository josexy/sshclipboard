package view

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/core"
	"github.com/josexy/sshclipboard/internal/rules"
	"github.com/josexy/sshclipboard/internal/store"
	"github.com/josexy/sshclipboard/locales"
)

type rulesVM struct {
	dryRun  *ui.Signal[[]core.DryRunResult]
	running *ui.Signal[bool]
}

func newRules() rulesVM {
	return rulesVM{dryRun: ui.NewSignalFunc[[]core.DryRunResult](nil, nil), running: ui.NewSignal(false)}
}

type ruleDraft struct {
	r                                              store.Rule
	name, action, exts, glob, regex, dir, template *ui.Signal[string]
	image, file, text                              *ui.Signal[bool]
	minSize, maxSize, minW, maxW, minH, maxH       *ui.Signal[string]
	errs                                           *ui.Signal[map[string]error]
}

func actionLabel(a store.Action) string {
	if a == store.ActionSkip {
		return locales.ActionSkip()
	}
	return locales.ActionUpload()
}

// mb formats a byte limit in MB for its field.
func mb(p *int64) string {
	if p == nil {
		return ""
	}
	return oneDecimal(float64(*p) / store.MB)
}

func parseMB(s string) (*int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil, errNumber
	}
	n := int64(f * store.MB)
	return &n, nil
}

func newRuleDraft(r store.Rule) *ruleDraft {
	c := r.Conditions
	return &ruleDraft{
		r: r, name: ui.NewSignal(r.Name), action: ui.NewSignal(string(r.Action)),
		image: ui.NewSignal(slices.Contains(c.Kinds, store.KindImage)),
		file:  ui.NewSignal(slices.Contains(c.Kinds, store.KindFile)),
		text:  ui.NewSignal(slices.Contains(c.Kinds, store.KindText)),
		exts:  ui.NewSignal(strings.Join(c.Extensions, ", ")),
		glob:  ui.NewSignal(c.Glob), regex: ui.NewSignal(c.TextRegex),
		minSize: ui.NewSignal(mb(c.MinSize)), maxSize: ui.NewSignal(mb(c.MaxSize)),
		minW: ui.NewSignal(formatOptional(c.MinWidth)), maxW: ui.NewSignal(formatOptional(c.MaxWidth)),
		minH: ui.NewSignal(formatOptional(c.MinHeight)), maxH: ui.NewSignal(formatOptional(c.MaxHeight)),
		dir: ui.NewSignal(r.DirOverride), template: ui.NewSignal(r.TemplateOverride),
		errs: ui.NewSignalFunc[map[string]error](nil, nil),
	}
}

// rule builds the edited rule, with the fields' own parse errors.
func (vm *ruleDraft) rule() (store.Rule, map[string]error) {
	r := vm.r
	r.Name = vm.name.Peek()
	r.DirOverride, r.TemplateOverride = vm.dir.Peek(), vm.template.Peek()
	r.Action = store.Action(vm.action.Peek())
	errs := map[string]error{}
	c := store.Conditions{Glob: strings.TrimSpace(vm.glob.Peek()), TextRegex: vm.regex.Peek()}
	for _, k := range []struct {
		on   bool
		kind store.Kind
	}{{vm.image.Peek(), store.KindImage}, {vm.file.Peek(), store.KindFile}, {vm.text.Peek(), store.KindText}} {
		if k.on {
			c.Kinds = append(c.Kinds, k.kind)
		}
	}
	for _, e := range strings.Split(vm.exts.Peek(), ",") {
		if e = strings.TrimPrefix(strings.TrimSpace(e), "."); e != "" {
			c.Extensions = append(c.Extensions, e)
		}
	}
	var err error
	if c.MinSize, err = parseMB(vm.minSize.Peek()); err != nil {
		errs[rules.FieldSize] = err
	}
	if c.MaxSize, err = parseMB(vm.maxSize.Peek()); err != nil {
		errs[rules.FieldSize] = err
	}
	ints := func(s string, field string) *int {
		v, err := parseOptionalInt(s)
		if err != nil {
			errs[field] = err
			return nil
		}
		if v == nil {
			return nil
		}
		n := int(*v)
		return &n
	}
	c.MinWidth, c.MaxWidth = ints(vm.minW.Peek(), rules.FieldWidth), ints(vm.maxW.Peek(), rules.FieldWidth)
	c.MinHeight, c.MaxHeight = ints(vm.minH.Peek(), rules.FieldHeight), ints(vm.maxH.Peek(), rules.FieldHeight)
	r.Conditions = c
	if r.Action == store.ActionSkip {
		r.DirOverride, r.TemplateOverride = "", ""
	}
	return r, errs
}

// summary describes a rule's conditions in a line.
func ruleSummary(r store.Rule) string {
	c := r.Conditions
	var parts []string
	for _, k := range c.Kinds {
		parts = append(parts, kindLabel(k))
	}
	if len(c.Extensions) > 0 {
		parts = append(parts, "."+strings.Join(c.Extensions, ", ."))
	}
	if c.Glob != "" {
		parts = append(parts, c.Glob)
	}
	if c.MinSize != nil {
		parts = append(parts, "≥ "+HumanSize(*c.MinSize))
	}
	if c.MaxSize != nil {
		parts = append(parts, "≤ "+HumanSize(*c.MaxSize))
	}
	if c.MinWidth != nil || c.MaxWidth != nil || c.MinHeight != nil || c.MaxHeight != nil {
		parts = append(parts, formatOptional(c.MinWidth)+"–"+formatOptional(c.MaxWidth)+" × "+
			formatOptional(c.MinHeight)+"–"+formatOptional(c.MaxHeight)+" px")
	}
	if c.TextRegex != "" {
		parts = append(parts, "/"+c.TextRegex+"/")
	}
	if len(parts) == 0 {
		return locales.RuleAny()
	}
	return strings.Join(parts, " · ")
}

func (a *App) reorderRules(rows []int, to int) {
	list := a.state.Peek().Rules
	ids := make([]int64, 0, len(list))
	moving := map[int]bool{}
	for _, r := range rows {
		moving[r] = true
	}
	for i := 0; i <= len(list); i++ {
		if i == to {
			for _, r := range rows {
				ids = append(ids, list[r].ID)
			}
		}
		if i < len(list) && !moving[i] {
			ids = append(ids, list[i].ID)
		}
	}
	a.ctrl.ReorderRules(ids, nil)
}

func (a *App) rulesPage() {
	vm, t := &a.rules, s.Palette
	editing := ui.NewSignal[*ruleDraft](nil)
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		Heading(locales.RulesTitle(), 24).Style(s.Grow(1))
		button(iconFlaskConical, locales.TestClipboard()).Disabled(vm.running).OnClick(func() {
			vm.running.Set(true)
			a.ctrl.DryRun(func(results []core.DryRunResult) {
				// nil means the user has not run the test yet.
				if results == nil {
					results = []core.DryRunResult{}
				}
				vm.dryRun.Set(results)
				vm.running.Set(false)
			})
		})
		primaryButton(iconPlus, locales.RulesAdd()).Style(s.FontWeight(600)).OnClick(func() {
			editing.Set(newRuleDraft(store.Rule{Enabled: true, Action: store.ActionUpload}))
		})
	})
	ui.Text(locales.RulesIntro()).Style(s.TextColor(t.TextMuted))
	// A progress update publishes another slice, even for unchanged rules.
	list := ui.NewMemoFunc(func() []store.Rule { return a.state.Get().Rules },
		func(x, y []store.Rule) bool { return reflect.DeepEqual(x, y) })
	ui.Column().Style(panelStyle).Children(func() {
		ui.Show(func() bool { return len(list.Get()) == 0 }, func() {
			ui.Text(locales.RulesEmpty()).Style(s.TextColor(t.TextMuted), s.Padding(20))
		}, func() {
			ui.List(list, func(r store.Rule) int64 { return r.ID }, func(r store.Rule, row ui.ListRow) {
				ui.Row().Style(s.Gap(12), s.Padding(12, 14), s.Align(s.Center), s.MinHeight(64),
					s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.Border)).Children(func() {
					// Rows reorder by dragging; the grip shows it.
					icon(iconGripVertical).Style(s.TextColor(t.TextMuted))
					on := ui.NewSignal(r.Enabled)
					ui.Switch(on, "").Label(func() string { return locales.ActionFor(locales.RuleEnabled(), r.Name) }).OnChange(func() {
						a.ctrl.SetRuleEnabled(r.ID, on.Peek(), func(err error) {
							if err != nil {
								on.Set(r.Enabled)
							}
						})
					})
					ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
						name := ui.Text(r.Name).Style(s.FontWeight(s.Semibold), s.SingleLine(true)).TooltipTruncated()
						if !r.Enabled {
							name.Style(s.TextColor(t.TextMuted))
						}
						ui.Text(func() string { return actionLabel(r.Action) + " · " + ruleSummary(r) }).
							Style(s.TextColor(t.TextMuted), s.FontSize(13), s.SingleLine(true)).TooltipTruncated()
					})
					iconButton(iconArrowUp, func() string { return locales.ActionFor(locales.MoveUp(), r.Name) }, locales.MoveUp()).Disabled(func() bool { return row.Index() == 0 }).OnClick(func() {
						a.ctrl.MoveRule(r.ID, -1, nil)
					})
					iconButton(iconArrowDown, func() string { return locales.ActionFor(locales.MoveDown(), r.Name) }, locales.MoveDown()).Disabled(func() bool { return row.Index() == len(list.Get())-1 }).OnClick(func() {
						a.ctrl.MoveRule(r.ID, 1, nil)
					})
					iconButton(iconPencil, func() string { return locales.ActionFor(locales.Edit(), r.Name) }, locales.Edit()).OnClick(func() {
						editing.Set(newRuleDraft(r))
					})
					iconButton(iconTrash, func() string { return locales.ActionFor(locales.Delete(), r.Name) }, locales.Delete()).OnClick(func() {
						a.ctrl.DeleteRule(r.ID, nil)
					})
				})
			}).RowLabel(func(r store.Rule) string { return r.Name }).Reorder(a.reorderRules).Label(locales.RulesTitle()).
				Style(s.Height(func() float32 { return float32(len(list.Get())) * 64 }))
		})
		ui.Row().Style(s.Gap(12), s.Padding(12, 16), s.Align(s.Center), s.Background(t.Surface), s.Radius(panelRadius)).Children(func() {
			action := follow(func() string { return string(a.state.Get().Settings.DefaultAction) })
			ui.Text(locales.RulesDefault())
			selectNamed(action, actionLabel, store.ActionUpload, store.ActionSkip).Label(locales.RulesDefault()).Style(s.Width(140)).
				OnChange(func() { a.ctrl.SetDefaultAction(store.Action(action.Peek()), nil) })
		})
	})
	ui.Dynamic(func() {
		if results := vm.dryRun.Get(); results != nil {
			dryRunPanel(results)
		}
	})
	a.ruleDialog(editing)
}

func dryRunPanel(results []core.DryRunResult) {
	t := s.Palette
	ui.Column().Style(s.Gap(8), s.Padding(12), s.Radius(panelRadius), s.Background(t.Surface)).Role(ui.RoleRegion).
		Label(locales.DryRunTitle()).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			icon(iconFlaskConical).Style(s.TextColor(t.Accent))
			ui.Text(locales.DryRunTitle()).Style(s.FontWeight(s.Bold))
		})
		if len(results) == 0 {
			ui.Text(locales.DryRunEmpty()).Style(s.TextColor(t.TextMuted))
			return
		}
		cols := []ui.TableColumn{{Title: locales.ColEntry()}, {Title: locales.ColRule()}, {Title: locales.ColAction(), Width: 90},
			{Title: locales.ColRemotePath()}}
		// Names can repeat. Each run is immutable, so its row numbers are unique keys.
		indices := make([]int, len(results))
		for i := range indices {
			indices[i] = i
		}
		ui.Table(indices, func(i int) int { return i }, cols, func(row, col int) {
			r := results[row]
			switch col {
			case 0:
				ui.Text(r.Name)
			case 1:
				ui.Text(RuleText(r.RuleName))
			case 2:
				ui.Text(actionLabel(r.Action))
			case 3:
				if r.RemotePath != "" {
					ui.Text(r.RemotePath).TruncateMiddle()
				} else if r.Reason != "" {
					ui.Text(func() string { return ReasonText(r.Reason) }).Style(s.TextColor(t.TextMuted))
				}
			}
		}).Style(s.Height(float32(40 + 32*len(results))))
	})
}

func (a *App) ruleDialog(editing *ui.Signal[*ruleDraft]) {
	t := s.Palette
	ui.DialogFor(editing, func(vm *ruleDraft, panel ui.Element) {
		panel.Style(s.Width(560))
		title := locales.RuleEditTitle
		if vm.r.ID == 0 {
			title = locales.RuleNewTitle
		}
		panel.LabelledBy(Heading(title, 18))
		errOf := func(f string) func() string { return func() string { return ErrorText(vm.errs.Get()[f]) } }
		field := func(label string, control func()) *ui.FieldElement {
			return leftAlignedField(136, label, control)
		}
		size := ui.Current().Size()
		ui.ScrollView().KeepScrollbars(true).Style(s.MaxHeight(func() float32 {
			return min(600, size.Get().Height-160)
		}), s.Padding(4, 12, 4, 4)).Children(func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				field(locales.FieldName(), func() {
					ui.TextInput(vm.name).AutoFocus().Style(s.MaxWidth(300))
				}).
					Error(errOf(rules.FieldName))
				field(locales.FieldAction(), func() {
					selectNamed(vm.action, actionLabel, store.ActionUpload, store.ActionSkip).Style(s.MaxWidth(140))
				})
				leftAlignedGroup(136, locales.FieldKinds(), func() {
					ui.Row().Style(s.Gap(12)).Children(func() {
						ui.Checkbox(vm.image, locales.KindImages())
						ui.Checkbox(vm.file, locales.KindFiles())
						ui.Checkbox(vm.text, locales.KindText())
					})
				})
				field(locales.FieldExtensions(), func() {
					ui.TextInput(vm.exts).Style(s.MaxWidth(300))
				}).
					Description(locales.ExtensionsHint())
				field(locales.FieldGlob(), func() {
					ui.TextInput(vm.glob).Style(s.MaxWidth(300))
				}).
					Description(locales.GlobHint()).Error(errOf(rules.FieldGlob))
				// Each range is one row: minimum to maximum.
				rng := func(label, minLabel, maxLabel string, lo, hi *ui.Signal[string], key string) {
					leftAlignedGroup(136, label, func() {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.TextInput(lo).Style(s.Grow(1), s.MaxWidth(100)).Label(minLabel)
							ui.Text(locales.RangeTo()).Style(s.TextColor(t.TextMuted))
							ui.TextInput(hi).Style(s.Grow(1), s.MaxWidth(100)).Label(maxLabel)
						})
					}).Error(errOf(key))
				}
				rng(locales.FieldSize(), locales.FieldMinSize(), locales.FieldMaxSize(), vm.minSize, vm.maxSize, rules.FieldSize)
				rng(locales.FieldWidth(), locales.FieldMinWidth(), locales.FieldMaxWidth(), vm.minW, vm.maxW, rules.FieldWidth)
				rng(locales.FieldHeight(), locales.FieldMinHeight(), locales.FieldMaxHeight(), vm.minH, vm.maxH, rules.FieldHeight)
				field(locales.FieldRegex(), func() {
					ui.TextInput(vm.regex).Style(s.MaxWidth(300))
				}).
					Description(locales.RegexHint()).Error(errOf(rules.FieldRegex))
				ui.Show(func() bool { return store.Action(vm.action.Get()) == store.ActionUpload }, func() {
					field(locales.FieldDirOverride(), func() {
						ui.TextInput(vm.dir).Style(s.MaxWidth(300))
					}).
						Description(locales.DirOverrideHint()).Error(errOf(rules.FieldDir))
					field(locales.FieldTemplateOverride(), func() {
						ui.TextInput(vm.template).Style(s.MaxWidth(300))
					}).
						Description(locales.TemplateOverrideHint()).Error(errOf(rules.FieldTemplate))
				})
			})
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button(locales.Cancel()).OnClick(func() {
				editing.Set(nil)
			})
			ui.PrimaryButton(locales.Save()).Style(s.FontWeight(600)).OnClick(func() {
				r, errs := vm.rule()
				vm.errs.Set(errs)
				if len(errs) == 0 {
					a.ctrl.SaveRule(r, func(err error) {
						if editing.Peek() != vm {
							return
						}
						var re *rules.RuleError
						switch {
						case errors.As(err, &re):
							messages := map[string]error{}
							for _, f := range re.Fields {
								messages[f.Field] = f.Err
							}
							vm.errs.Set(messages)
						case err != nil:
							vm.errs.Set(map[string]error{rules.FieldName: err})
						default:
							editing.Set(nil)
						}
					})
				}
			})
		})
	})
}
