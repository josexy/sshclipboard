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
	errors            map[string]*ui.Signal[error]
}

func (vm *settingsVM) message(key string) *ui.Signal[error] {
	if vm.errors[key] == nil {
		vm.errors[key] = ui.NewSignalFunc[error](nil, nil)
	}
	return vm.errors[key]
}

func (vm *settingsVM) errorFor(key string) func() string {
	message := vm.message(key)
	return func() string {
		err := message.Get()
		if key == store.KeyLanguage && err != nil {
			return locales.SaveSettingFailed(err.Error())
		}
		return ErrorText(err)
	}
}

// setting binds an immediate setting. Only user edits send commands. A
// refused edit restores the persisted value, without another command.
func setting[T comparable](a *App, key string, read func(store.Settings) T, value func(T) any) (*ui.Signal[T], func()) {
	v := follow(func() T { return read(a.state.Get().Settings) })
	message := a.settings.message(key)
	return v, func() {
		next := v.Peek()
		message.Set(nil)
		a.ctrl.SetSetting(key, value(next), func(err error) {
			if err != nil && v.Peek() == next {
				v.Set(read(a.ctrl.State().Settings))
				message.Set(err)
			}
		})
	}
}

func languageLabel(language store.Language) string {
	switch language {
	case store.LanguageEnglish:
		return locales.LanguageEnglish()
	case store.LanguageChinese:
		return locales.LanguageChinese()
	}
	return locales.LanguageSystem()
}

func modeLabel(mode store.CaptureMode) string {
	if mode == store.CaptureManual {
		return locales.ModeManual()
	}
	return locales.ModeAutomatic()
}

func policyLabel(policy store.NotifyPolicy) string {
	switch policy {
	case store.NotifyAll:
		return locales.NotifyAll()
	case store.NotifyOff:
		return locales.NotifyOff()
	}
	return locales.NotifyErrors()
}

func (a *App) settingsPage() {
	vm := &a.settings
	if vm.errors == nil {
		st := a.state.Peek().Settings
		vm.errors = map[string]*ui.Signal[error]{}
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
		return field(label, func() { ui.Switch(on, "").OnChange(change) }).Style(s.Align(s.Start)).Error(vm.errorFor(key))
	}
	set := func(key string, value any) {
		message := vm.message(key)
		message.Set(nil)
		a.ctrl.SetSetting(key, value, func(err error) { message.Set(err) })
	}
	Heading(locales.SettingsTitle(), 24)
	section := func(svg *ui.SVG, title string, fields func()) {
		formSection(svg, title, fields).Style(panelStyle, s.Padding(16, 20))
	}
	ui.Column().Style(s.Gap(12), s.Width(s.Fill)).Children(func() {
		section(iconSettings, locales.GroupGeneral(), func() {
			lang, change := setting(a, store.KeyLanguage, func(st store.Settings) string {
				return string(st.Language)
			}, func(v string) any { return store.Language(v) })
			field(locales.Language(), func() {
				selectNamed(lang, languageLabel, store.LanguageSystem, store.LanguageEnglish, store.LanguageChinese).
					Style(s.MaxWidth(200)).OnChange(change)
			}).Error(vm.errorFor(store.KeyLanguage))
			sources := []store.Appearance{store.AppearanceSystem, store.AppearanceLight, store.AppearanceDark}
			source, changeAppearance := setting(a, store.KeyAppearance, func(st store.Settings) int {
				return max(0, slices.Index(sources, st.Appearance))
			}, func(i int) any { return sources[i] })
			leftAlignedGroup(192, locales.GroupAppearance(), func() {
				ui.Segmented(source, locales.AppearanceSystem(), locales.AppearanceLight(), locales.AppearanceDark()).
					Style(s.AlignSelf(s.Start)).OnChange(changeAppearance)
			}).Error(vm.errorFor(store.KeyAppearance))
			policy, notify := setting(a, store.KeyNotifications, func(st store.Settings) string { return string(st.Notifications) }, func(v string) any { return store.NotifyPolicy(v) })
			field(locales.GroupNotifications(), func() {
				selectNamed(policy, policyLabel, store.NotifyAll, store.NotifyErrors, store.NotifyOff).Style(s.MaxWidth(200)).OnChange(notify)
			}).Error(vm.errorFor(store.KeyNotifications))
			sw(locales.StartAtLogin(), store.KeyStartAtLogin, func(st store.Settings) bool { return st.StartAtLogin })
			sw(locales.StartHidden(), store.KeyStartHidden, func(st store.Settings) bool { return st.StartHidden })
			sw(locales.CloseToTray(), store.KeyCloseToTray, func(st store.Settings) bool { return st.CloseToTray })
		})
		section(iconClipboardList, locales.GroupCapture(), func() {
			mode, change := setting(a, store.KeyCaptureMode, func(st store.Settings) string { return string(st.CaptureMode) }, func(v string) any { return store.CaptureMode(v) })
			field(locales.CaptureMode(), func() {
				selectNamed(mode, modeLabel, store.CaptureAuto, store.CaptureManual).Style(s.MaxWidth(260)).OnChange(change)
			}).Error(vm.errorFor(store.KeyCaptureMode))
			saveHotkey := func(hk string) {
				message := vm.message(store.KeyHotkey)
				message.Set(nil)
				before := vm.hotkey.Peek()
				a.ctrl.SetSetting(store.KeyHotkey, hk, func(err error) {
					if vm.hotkey.Peek() != before {
						return
					}
					if err != nil {
						message.Set(err)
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
			}).Error(vm.errorFor(store.KeyHotkey))
			sw(locales.Confidential(), store.KeyConfidentialProtection, func(st store.Settings) bool { return st.ConfidentialProtection }).
				Description(locales.ConfidentialHint())
		})
		section(iconHardDriveUpload, locales.GroupStorage(), func() {
			folder := func() string { return a.state.Get().Settings.StagingDir }
			leftAlignedGroup(192, locales.StagingFolder(), func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(func() string {
						if path := folder(); path != "" {
							return path
						}
						return locales.StagingDefault(a.plat.DefaultStaging)
					}).TruncateMiddle().Style(s.SingleLine(true)).TooltipTruncated()
					button(iconFolderOpen, locales.Choose()).Label(locales.Choose()).Style(s.NoShrink(true)).OnClick(func() {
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
			}).Error(vm.errorFor(store.KeyStagingDir))
			num := func(label, key string, value *ui.Signal[string]) {
				message := vm.message(key)
				commit := func() {
					n, err := strconv.Atoi(value.Peek())
					if err != nil || n < 1 {
						message.Set(errNumber)
						return
					}
					set(key, n)
				}
				field(label, func() {
					ui.TextInput(value).OnSubmit(commit).OnFocusLeave(commit).Style(s.MaxWidth(100))
				}).Error(vm.errorFor(key))
			}
			num(locales.RetentionCount(), store.KeyRetentionCount, vm.retCount)
			num(locales.RetentionDays(), store.KeyRetentionDays, vm.retDays)
		})
		ui.Row().Style(s.Gap(8), s.TextColor(s.Palette.TextMuted), s.Align(s.Center)).Role(ui.RoleGroup).Label(locales.GroupAbout()).Children(func() {
			ui.Text(locales.AppName()).Style(s.FontWeight(s.Semibold))
			ui.Text(locales.Version(a.plat.Version))
		})
	})
}
