package view

import (
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/store"
	"github.com/josexy/sshclipboard/locales"
)

type settingsVM struct {
	hotkey            *ui.Signal[string]
	hotkeyDirty       *ui.Signal[bool]
	retCount, retDays *ui.Signal[string]
	errors            map[string]*ui.Signal[string]
}

func (vm *settingsVM) message(key string) *ui.Signal[string] {
	if vm.errors[key] == nil {
		vm.errors[key] = ui.NewSignal("")
	}
	return vm.errors[key]
}

// setting binds an immediate setting. Only user edits send commands. A
// refused edit restores the persisted value, without another command.
func setting[T comparable](a *App, key string, read func(store.Settings) T, value func(T) any) (*ui.Signal[T], func()) {
	v := follow(func() T { return read(a.state.Get().Settings) })
	message := a.settings.message(key)
	return v, func() {
		next := v.Peek()
		message.Set("")
		a.ctrl.SetSetting(key, value(next), func(err error) {
			if err != nil && v.Peek() == next {
				v.Set(read(a.ctrl.State().Settings))
				message.Set(ErrorText(err))
			}
		})
	}
}

func (a *App) settingsPage() {
	vm := &a.settings
	if vm.errors == nil {
		st := a.state.Peek().Settings
		vm.errors = map[string]*ui.Signal[string]{}
		vm.hotkey, vm.hotkeyDirty = ui.NewSignal(st.Hotkey), ui.NewSignal(false)
		vm.retCount, vm.retDays = ui.NewSignal(strconv.Itoa(st.RetentionCount)), ui.NewSignal(strconv.Itoa(st.RetentionDays))
	}
	ui.Watch(func() string { return a.state.Get().Settings.Hotkey }, func(key, _ string) {
		if !vm.hotkeyDirty.Peek() {
			vm.hotkey.Set(key)
		}
	})
	field := func(label string, control func()) *ui.FieldElement { return leftAlignedField(192, label, control) }
	sw := func(label, key string, read func(store.Settings) bool) *ui.FieldElement {
		on, change := setting(a, key, read, func(b bool) any { return b })
		return field(label, func() { ui.Switch(on, "").OnChange(change) }).Style(s.Align(s.Start)).Error(vm.message(key))
	}
	set := func(key string, value any) {
		message := vm.message(key)
		message.Set("")
		a.ctrl.SetSetting(key, value, func(err error) { message.Set(ErrorText(err)) })
	}
	Heading(locales.SettingsTitle(), 24)
	ui.Column().Style(s.Gap(12)).Children(func() {
		ui.Fieldset(locales.GroupGeneral(), func() {
			sw(locales.StartAtLogin(), store.KeyStartAtLogin, func(st store.Settings) bool { return st.StartAtLogin })
			sw(locales.StartHidden(), store.KeyStartHidden, func(st store.Settings) bool { return st.StartHidden })
			sw(locales.CloseToTray(), store.KeyCloseToTray, func(st store.Settings) bool { return st.CloseToTray })
		})
		ui.Fieldset(locales.GroupCapture(), func() {
			modes := []string{locales.ModeAutomatic(), locales.ModeManual()}
			mode, change := setting(a, store.KeyCaptureMode, func(st store.Settings) string {
				if st.CaptureMode == store.CaptureManual {
					return modes[1]
				}
				return modes[0]
			}, func(label string) any {
				if label == modes[1] {
					return store.CaptureManual
				}
				return store.CaptureAuto
			})
			field(locales.CaptureMode(), func() {
				ui.Select(mode, modes).Style(s.MaxWidth(260)).OnChange(change)
			}).Error(vm.message(store.KeyCaptureMode))
			saveHotkey := func(hk string) {
				message := vm.message(store.KeyHotkey)
				message.Set("")
				before := vm.hotkey.Peek()
				a.ctrl.SetSetting(store.KeyHotkey, hk, func(err error) {
					if vm.hotkey.Peek() != before {
						return
					}
					if err != nil {
						message.Set(ErrorText(err))
						return
					}
					vm.hotkey.Set(hk)
					vm.hotkeyDirty.Set(false)
				})
			}
			field(locales.Hotkey(), func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(vm.hotkey).Placeholder(locales.HotkeyNone()).OnChange(func() { vm.hotkeyDirty.Set(true) }).
						Style(s.Grow(1), s.MaxWidth(180)).Label(locales.Hotkey())
					ui.Button(locales.HotkeySet()).Style(s.NoShrink(true)).Disabled(func() bool { return !vm.hotkeyDirty.Get() }).
						OnClick(func() { saveHotkey(vm.hotkey.Peek()) })
					ui.Button(locales.HotkeyDisable()).Style(s.NoShrink(true)).Disabled(func() bool { return a.state.Get().Settings.Hotkey == "" }).
						OnClick(func() { saveHotkey("") })
				})
			}).Error(vm.message(store.KeyHotkey))
			sw(locales.Confidential(), store.KeyConfidentialProtection, func(st store.Settings) bool { return st.ConfidentialProtection }).
				Description(locales.ConfidentialHint())
		})
		ui.Fieldset(locales.GroupAppearance(), func() {
			sources := []store.Appearance{store.AppearanceSystem, store.AppearanceLight, store.AppearanceDark}
			source, change := setting(a, store.KeyAppearance, func(st store.Settings) int {
				return max(0, slices.Index(sources, st.Appearance))
			}, func(i int) any { return sources[i] })
			field(locales.GroupAppearance(), func() {
				ui.Segmented(source, locales.AppearanceSystem(), locales.AppearanceLight(), locales.AppearanceDark()).
					Style(s.AlignSelf(s.Start)).OnChange(change)
			}).Error(vm.message(store.KeyAppearance))
		})
		ui.Fieldset(locales.GroupNotifications(), func() {
			policies := []store.NotifyPolicy{store.NotifyAll, store.NotifyErrors, store.NotifyOff}
			labels := []string{locales.NotifyAll(), locales.NotifyErrors(), locales.NotifyOff()}
			policy, change := setting(a, store.KeyNotifications, func(st store.Settings) string {
				if i := slices.Index(policies, st.Notifications); i >= 0 {
					return labels[i]
				}
				return labels[1]
			}, func(label string) any { return policies[slices.Index(labels, label)] })
			field(locales.GroupNotifications(), func() {
				ui.Select(policy, labels).Style(s.MaxWidth(200)).OnChange(change)
			}).Error(vm.message(store.KeyNotifications))
		})
		ui.Fieldset(locales.GroupStorage(), func() {
			folder := func() string { return a.state.Get().Settings.StagingDir }
			field(locales.StagingFolder(), func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(func() string {
						if path := folder(); path != "" {
							return path
						}
						return locales.StagingDefault(a.plat.DefaultStaging)
					}).TruncateMiddle().Style(s.MaxWidth(320))
					button(iconFolderOpen, locales.Choose()).Style(s.NoShrink(true)).OnClick(func() {
						if a.plat.PickFolder != nil {
							a.plat.PickFolder(func(p string) {
								if p != "" {
									set(store.KeyStagingDir, p)
								}
							})
						}
					})
					ui.Button(locales.UseDefault()).Style(s.NoShrink(true)).Disabled(func() bool { return folder() == "" }).
						OnClick(func() { set(store.KeyStagingDir, "") })
				})
			}).Error(vm.message(store.KeyStagingDir))
			num := func(label, key string, value *ui.Signal[string]) {
				message := vm.message(key)
				commit := func() {
					n, err := strconv.Atoi(value.Peek())
					if err != nil || n < 1 {
						message.Set(locales.ErrNumber())
						return
					}
					set(key, n)
				}
				field(label, func() {
					ui.TextInput(value).OnSubmit(commit).OnFocusLeave(commit).Style(s.MaxWidth(100))
				}).Error(message)
			}
			num(locales.RetentionCount(), store.KeyRetentionCount, vm.retCount)
			num(locales.RetentionDays(), store.KeyRetentionDays, vm.retDays)
		})
		ui.Fieldset(locales.GroupAbout(), func() {
			field(locales.AppName(), func() { ui.Text(locales.Version(a.plat.Version)) })
		})
	})
}
