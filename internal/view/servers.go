package view

import (
	"errors"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/core"
	"github.com/josexy/sshclipboard/internal/sshconn"
	"github.com/josexy/sshclipboard/internal/store"
	"github.com/josexy/sshclipboard/locales"
)

// Each editor has its own signals. A callback from a previous editor
// cannot replace the current draft.
type serverDraft struct {
	p                                                      store.Profile
	name, host, port, username                             *ui.Signal[string]
	auth, keyPath, password, passphrase                    *ui.Signal[string]
	proxy, proxyHost, proxyPort, proxyUsername, proxyPass  *ui.Signal[string]
	remoteDir, conflict, fileMode, copyTemplate, separator *ui.Signal[string]
	createDirs, copyBack, shellQuote                       *ui.Signal[bool]

	errs            *ui.Signal[core.FieldErrors]
	formErr         *ui.Signal[string]
	saving, testing *ui.Signal[bool]
	test            *ui.Signal[*sshconn.CheckResult]
	saved           *ui.Signal[bool]
	sessionOnly     bool
	revision        uint64
}

func authLabel(m store.AuthMethod) string {
	switch m {
	case store.AuthKey:
		return locales.AuthKey()
	case store.AuthAgent:
		return locales.AuthAgent()
	}
	return locales.AuthPassword()
}

func proxyLabel(t store.ProxyType) string {
	if t == store.ProxySOCKS5 {
		return locales.ProxySOCKS5()
	}
	return locales.ProxyNone()
}

func conflictLabel(p store.ConflictPolicy) string {
	switch p {
	case store.ConflictOverwrite:
		return locales.ConflictOverwrite()
	case store.ConflictSkip:
		return locales.ConflictSkip()
	}
	return locales.ConflictRename()
}

func separatorLabel(value string) string {
	if value == "\n" {
		return locales.SeparatorNewline()
	}
	return locales.SeparatorSpace()
}

func newServerDraft(p store.Profile) *serverDraft {
	fileMode := ""
	if p.FileMode >= 0 {
		fileMode = "0" + strconv.FormatInt(int64(p.FileMode), 8)
	}
	return &serverDraft{
		p: p, name: ui.NewSignal(p.Name), host: ui.NewSignal(p.Host), port: ui.NewSignal(strconv.Itoa(p.Port)),
		username: ui.NewSignal(p.Username), auth: ui.NewSignal(string(p.AuthMethod)), keyPath: ui.NewSignal(p.KeyPath),
		password: ui.NewSignal(""), passphrase: ui.NewSignal(""), proxyPass: ui.NewSignal(""),
		proxy: ui.NewSignal(string(p.Proxy.Type)), proxyHost: ui.NewSignal(p.Proxy.Host),
		proxyPort: ui.NewSignal(strconv.Itoa(p.Proxy.Port)), proxyUsername: ui.NewSignal(p.Proxy.Username),
		remoteDir: ui.NewSignal(p.RemoteDir), createDirs: ui.NewSignal(p.CreateDirs), conflict: ui.NewSignal(string(p.ConflictPolicy)),
		fileMode: ui.NewSignal(fileMode), copyBack: ui.NewSignal(p.CopyBack), copyTemplate: ui.NewSignal(p.CopyTemplate),
		separator: ui.NewSignal(p.CopySeparator), shellQuote: ui.NewSignal(p.ShellQuote),
		errs: ui.NewSignalFunc[core.FieldErrors](nil, nil), formErr: ui.NewSignal(""),
		saved: ui.NewSignal(false), saving: ui.NewSignal(false), testing: ui.NewSignal(false), test: ui.NewSignal[*sshconn.CheckResult](nil),
	}
}

func (vm *serverDraft) errorFor(field string) func() string {
	return func() string { return ErrorText(vm.errs.Get()[field]) }
}

func savedHint(saved bool) string {
	if saved {
		return locales.SecretSaved()
	}
	return ""
}

// input builds what the form saves, with its own parse errors.
func (vm *serverDraft) input() (core.ProfileInput, core.FieldErrors) {
	p := vm.p
	p.Name, p.Host, p.Username = vm.name.Peek(), vm.host.Peek(), vm.username.Peek()
	p.KeyPath, p.RemoteDir = vm.keyPath.Peek(), vm.remoteDir.Peek()
	p.Proxy.Host, p.Proxy.Username = vm.proxyHost.Peek(), vm.proxyUsername.Peek()
	p.CopyTemplate, p.CopyBack = vm.copyTemplate.Peek(), vm.copyBack.Peek()
	p.ShellQuote, p.CreateDirs = vm.shellQuote.Peek(), vm.createDirs.Peek()
	fe := core.FieldErrors{}
	port, err := strconv.Atoi(strings.TrimSpace(vm.port.Peek()))
	if err != nil {
		fe[core.FieldPort] = core.ErrPortRange
	}
	p.Port = port
	p.FileMode = -1
	if m := strings.TrimSpace(vm.fileMode.Peek()); m != "" {
		v, err := strconv.ParseInt(m, 8, 32)
		if err != nil || v < 0 || v > 0o7777 {
			fe[core.FieldFileMode] = core.ErrFileMode
		}
		p.FileMode = int(v)
	}
	p.AuthMethod = store.AuthMethod(vm.auth.Peek())
	p.Proxy.Type = store.ProxyType(vm.proxy.Peek())
	// A disabled proxy keeps its last saved port.
	if p.Proxy.Enabled() {
		port, err := strconv.Atoi(strings.TrimSpace(vm.proxyPort.Peek()))
		if err != nil {
			fe[core.FieldProxyPort] = core.ErrPortRange
		}
		p.Proxy.Port = port
	}
	p.ConflictPolicy = store.ConflictPolicy(vm.conflict.Peek())
	p.CopySeparator = vm.separator.Peek()
	in := core.ProfileInput{Profile: p}
	if vm.password.Peek() != "" {
		in.Password = core.SecretInput{Value: vm.password.Peek(), Set: true}
	}
	if vm.passphrase.Peek() != "" {
		in.Passphrase = core.SecretInput{Value: vm.passphrase.Peek(), Set: true}
	}
	if vm.proxyPass.Peek() != "" {
		in.ProxyPassword = core.SecretInput{Value: vm.proxyPass.Peek(), Set: true}
	}
	if len(fe) == 0 {
		fe = nil
	}
	return in, fe
}

func (a *App) setupServer() {
	t := s.Palette
	ui.Column().Style(s.Grow(1), s.Justify(s.Center), s.Align(s.Center), s.Gap(14)).Children(func() {
		ui.Row().Style(s.Padding(14), s.Background(selectedColor), s.Radius(16)).Children(func() {
			ui.Icon(iconServer).Style(s.Width(32), s.Height(32), s.TextColor(t.Accent))
		})
		Heading(locales.ActivitySetup(), 21)
		ui.Text(locales.ActivitySetupHint()).Style(s.MaxWidth(360), s.TextAlign(s.Center), s.TextColor(t.TextMuted))
		primaryButton(iconPlus, locales.ServersAdd()).Style(s.Margin(6, 0), s.Padding(9, 16), s.FontWeight(s.Semibold)).OnClick(a.openFirstServer)
	})
}

func (a *App) openFirstServer() {
	if a.server.Peek() == nil {
		a.server.Set(newServerDraft(store.NewProfile()))
	}
	a.Navigate(PageServers)
}

func (a *App) serversPage() {
	profiles := func() []store.Profile { return a.state.Get().Profiles }
	// Open the active profile the first time the list becomes available.
	// A tray change or a progress update must never replace an editor.
	ui.Watch(func() bool { return a.server.Get() == nil && len(profiles()) != 0 }, func(choose, _ bool) {
		if choose {
			st := a.state.Peek()
			choice := st.Profiles[0]
			for _, p := range st.Profiles {
				if st.Active != nil && st.Active.ID == p.ID {
					choice = p
					break
				}
			}
			a.server.Set(newServerDraft(choice))
		}
	})
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		Heading(locales.ServersTitle(), 24).Style(s.Grow(1))
		ui.Show(func() bool { vm := a.server.Get(); return vm != nil && vm.p.ID != 0 }, func() {
			primaryButton(iconPlus, locales.ServersAdd()).Style(s.FontWeight(s.Semibold)).OnClick(func() {
				a.server.Set(newServerDraft(store.NewProfile()))
			})
		})
	})
	ui.Show(func() bool { return a.server.Get() == nil }, a.setupServer, func() {
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Gap(16), s.Align(s.Stretch)).Children(func() {
			ui.Show(func() bool { return len(profiles()) != 0 }, func() { a.serverList(profiles) })
			ui.DynamicOn(a.server.Get, func(vm *serverDraft) {
				if vm == nil {
					return
				}
				ui.Column().Style(panelStyle, s.Grow(1), s.MinWidth(0), s.MaxWidth(900)).Children(func() {
					a.serverForm(vm)
				})
			})
		})
	})
}

func (a *App) serverList(profiles func() []store.Profile) {
	size, t := ui.Current().Size(), s.Palette
	width := func() float32 { return min(214, max(162, size.Get().Width*0.18)) }
	ui.ScrollView().Style(s.Width(width), s.Gap(6), s.NoShrink(true), s.Padding(3)).
		Role(ui.RoleList).Label(locales.ServersTitle()).Children(func() {
		ui.For(profiles, func(p store.Profile) int64 { return p.ID }, func(p store.Profile) {
			active := func() bool { v := a.state.Get().Active; return v != nil && v.ID == p.ID }
			selected := func() bool { vm := a.server.Get(); return vm != nil && vm.p.ID == p.ID }
			ui.Button("").Key(p.ID).Style(s.Width(s.Fill), s.Padding(10), s.Background(panelColor), s.Gap(8),
				s.Checked(s.Background(selectedColor), s.BorderColor(t.Accent), s.TextColor(t.Text))).
				Selected(selected).Label(p.Name).Description(func() string {
				if active() {
					return locales.ServerActive()
				}
				return ""
			}).OnClick(func() {
				if vm := a.server.Peek(); vm == nil || vm.p.ID != p.ID {
					a.server.Set(newServerDraft(p))
				}
			}).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(p.Name).Style(s.SingleLine(true), s.FontWeight(s.Semibold), s.Grow(1)).TooltipTruncated()
						ui.Show(active, func() { ui.Badge(locales.ServerActive()) })
					})
					ui.Text(p.Host).Style(s.FontSize(13), s.TextColor(t.TextMuted), s.SingleLine(true)).TooltipTruncated()
				})
			})
		})
	})
}

func (a *App) serverForm(vm *serverDraft) {
	t := s.Palette
	id := vm.p.ID
	deleteOpen := ui.NewSignal(false)
	ui.Row().Style(s.Gap(8), s.Padding(10, 16), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.Border)).Children(func() {
		Heading(func() string {
			if id == 0 {
				return locales.ServerNew()
			}
			return vm.p.Name
		}, 18).Style(s.Grow(1), s.SingleLine(true)).TooltipTruncated()
		if id != 0 {
			ui.Show(func() bool { p := a.state.Get().Active; return p == nil || p.ID != id }, func() {
				button(iconCircleDot, locales.MakeActive()).OnClick(func() { a.ctrl.SetActiveProfile(id, nil) })
			})
			duplicate, remove := locales.Duplicate(), locales.Delete()
			iconButton(iconCopy, duplicate, duplicate).OnClick(func() { a.ctrl.DuplicateProfile(id, nil) })
			iconButton(iconTrash, remove, remove).OnClick(func() { deleteOpen.Set(true) })
		}
	})
	// Keep profile selection and the actions in reach even when the
	// connection needs a key, a proxy, or several validation messages.
	ui.ScrollView().KeepScrollbars(true).Style(s.Grow(1), s.MinHeight(0), s.Gap(22), s.Padding(16, 20)).Children(func() {
		a.serverFields(vm)
	})
	ui.Show(func() bool { return vm.formErr.Get() != "" }, func() {
		ui.Text(func() string { return locales.SomethingWrong(vm.formErr.Get()) }).Style(s.Padding(8, 16), s.TextColor(t.Danger)).Role(ui.RoleAlert)
	})
	if vm.sessionOnly {
		ui.Text(locales.SecretSessionOnly()).Style(s.Padding(8, 16), s.TextColor(t.Warning))
	}
	ui.DynamicOn(vm.test.Get, func(r *sshconn.CheckResult) {
		if r == nil {
			return
		}
		ui.Row().Style(s.Padding(10, 14), s.Radius(panelRadius), s.Background(t.Surface)).Role(ui.RoleStatus).Children(func() {
			if r.OK() {
				iconText(iconCircleCheck, locales.TestOK(r.Dir), t.Success)
			} else {
				iconText(iconCircleX, func() string {
					detail := ReasonText(core.FailureReason(r.Err))
					if r.Dir != "" && errors.Is(r.Err, sshconn.ErrRemoteDirMissing) {
						detail = locales.ErrRemoteDirMissing(r.Dir)
					}
					return locales.TestFailed(StepText(r.Step), detail)
				}, t.Danger)
			}
		})
	})
	ui.Row().Style(s.Gap(10), s.Padding(12, 16), s.Align(s.Center), s.BorderWidth(1, 0, 0, 0), s.BorderColor(t.Border)).Children(func() {
		button(iconPlugZap, func() string {
			if vm.testing.Get() {
				return locales.Testing()
			}
			return locales.TestConnection()
		}).Disabled(vm.testing).OnClick(func() {
			in, fe := vm.input()
			vm.errs.Set(fe)
			if fe != nil {
				return
			}
			vm.testing.Set(true)
			vm.test.Set(nil)
			revision := vm.revision
			a.ctrl.TestConnection(in, func(r sshconn.CheckResult) {
				vm.testing.Set(false)
				if vm.revision == revision {
					vm.test.Set(&r)
				}
			})
		})
		ui.Spacer()
		if id == 0 {
			ui.Button(locales.Cancel()).Disabled(vm.saving).OnClick(func() { a.server.Set(nil) })
		}
		ui.Show(vm.saved, func() {
			iconText(iconCheck, locales.Saved(), t.Success).Role(ui.RoleStatus)
		})
		save := func() {
			if !vm.saving.Peek() {
				a.saveServer(vm)
			}
		}
		ui.Shortcut(ui.Cmd, ui.KeyS, save)
		primaryButton(iconSave, locales.Save()).Style(s.FontWeight(s.Semibold)).Disabled(vm.saving).
			KeyShortcuts(ui.Cmd, ui.KeyS).Tooltip(ui.ShortcutText(ui.Cmd, ui.KeyS)).OnClick(save)
	})

	localizedAlert(func(m locales.Messages) {
		ui.AlertDialog(deleteOpen, func() string { return m.DeleteServerTitle(vm.name.Get()) }, m.DeleteServerMessage(),
			ui.AlertButton{Label: m.Cancel()}, ui.AlertButton{Label: m.Delete(), Destructive: true, OnClick: func() {
				a.ctrl.DeleteProfile(id, func(err error) {
					if err == nil && a.server.Peek() == vm {
						a.server.Set(nil)
					}
				})
			}})
	})
}

func (a *App) serverFields(vm *serverDraft) {
	t := s.Palette
	// Keep element references local to this mounted editor. On a failed
	// save, reveal the first invalid field, including its error text.
	controls := map[string]*ui.FieldElement{}
	field := func(key, label string, control func()) *ui.FieldElement {
		width := float32(160)
		switch key {
		case core.FieldPort:
			width = 36
		case core.FieldProxyPort:
			width = 76
		}
		f := leftAlignedField(width, label, control)
		f.Control().OnChange(vm.edited)
		if key != "" {
			controls[key] = f
			f.Error(vm.errorFor(key))
		}
		return f
	}
	formSection(iconServer, locales.ServerConnection(), func() {
		field(core.FieldName, locales.FieldName(), func() {
			name := serverInput(vm.name).Style(s.MaxWidth(360))
			if vm.p.ID == 0 {
				name.AutoFocus()
			}
		})
		ui.Row().Style(s.Align(s.Start), s.Gap(12), s.MaxWidth(532)).Children(func() {
			field(core.FieldHost, locales.FieldHost(), func() {
				serverInput(vm.host)
			}).Style(s.Grow(1))
			field(core.FieldPort, locales.FieldPort(), func() {
				serverInput(vm.port)
			}).Style(s.Width(126))
		})
		field(core.FieldUsername, locales.FieldUsername(), func() {
			serverInput(vm.username).Style(s.MaxWidth(360))
		})
		field("", locales.FieldAuth(), func() {
			selectNamed(vm.auth, authLabel, store.AuthPassword, store.AuthKey, store.AuthAgent).Style(s.MaxWidth(200))
		})
		ui.DynamicOn(vm.auth.Get, func(method string) {
			switch store.AuthMethod(method) {
			case store.AuthPassword:
				ph := func() string { return savedHint(a.state.Get().Saved[vm.p.ID].Password) }
				field("", locales.FieldPassword(), func() {
					serverInput(vm.password).Password(true).Placeholder(ph).Style(s.MaxWidth(360))
				})
			case store.AuthKey:
				field(core.FieldKeyPath, locales.FieldKeyPath(), func() {
					ui.Row().Style(s.Gap(8)).Children(func() {
						serverInput(vm.keyPath).Style(s.Grow(1), s.MaxWidth(360)).Label(locales.FieldKeyPath())
						button(iconFolderOpen, locales.Browse()).Style(s.NoShrink(true)).OnClick(func() {
							if a.plat.PickFile == nil {
								return
							}
							a.plat.PickFile(func(p string) {
								if p != "" {
									vm.keyPath.Set(p)
									vm.edited()
								}
							})
						})
					})
				})
				ph := func() string { return savedHint(a.state.Get().Saved[vm.p.ID].Passphrase) }
				field("", locales.FieldPassphrase(), func() {
					serverInput(vm.passphrase).Password(true).Placeholder(ph).Style(s.MaxWidth(360))
				})
			case store.AuthAgent:
				ui.Text(locales.AgentHint()).Style(s.TextColor(t.TextMuted), s.MaxWidth(420))
			}
		})
		field("", locales.FieldProxy(), func() {
			selectNamed(vm.proxy, proxyLabel, store.ProxyNone, store.ProxySOCKS5).Style(s.MaxWidth(200))
		}).
			Description(func() string {
				if store.ProxyType(vm.proxy.Get()) == store.ProxySOCKS5 {
					return locales.ProxyHint()
				}
				return ""
			})
		ui.Show(func() bool { return store.ProxyType(vm.proxy.Get()) == store.ProxySOCKS5 }, func() {
			ui.Row().Style(s.Align(s.Start), s.Gap(12), s.MaxWidth(532)).Children(func() {
				field(core.FieldProxyHost, locales.FieldProxyHost(), func() {
					serverInput(vm.proxyHost)
				}).Style(s.Grow(1))
				field(core.FieldProxyPort, locales.FieldProxyPort(), func() {
					serverInput(vm.proxyPort)
				}).Style(s.Width(166))
			})
			field("", locales.FieldProxyUsername(), func() {
				serverInput(vm.proxyUsername).Style(s.MaxWidth(360))
			}).
				Description(locales.ProxyUsernameHint())
			ph := func() string { return savedHint(a.state.Get().Saved[vm.p.ID].ProxyPassword) }
			field("", locales.FieldProxyPassword(), func() {
				serverInput(vm.proxyPass).Password(true).Placeholder(ph).Style(s.MaxWidth(360))
			})
		})
	})
	formSection(iconFolderOpen, locales.ServerDestination(), func() {
		field(core.FieldRemoteDir, locales.FieldRemoteDir(), func() {
			serverInput(vm.remoteDir).Style(s.MaxWidth(360))
		}).
			Description(locales.RemoteDirHint())
		field("", locales.FieldCreateDirs(), func() {
			ui.Switch(vm.createDirs, "")
		}).Style(s.Align(s.Start))
		field("", locales.FieldConflict(), func() {
			selectNamed(vm.conflict, conflictLabel, store.ConflictRename, store.ConflictOverwrite, store.ConflictSkip).Style(s.MaxWidth(200))
		})
		field(core.FieldFileMode, locales.FieldFileMode(), func() {
			serverInput(vm.fileMode).Placeholder("0644").Style(s.MaxWidth(100))
		}).
			Description(locales.FileModeHint())
	})
	formSection(iconClipboardCopy, locales.ServerClipboard(), func() {
		field("", locales.FieldCopyBack(), func() {
			ui.Switch(vm.copyBack, "")
		}).
			Style(s.Align(s.Start)).Description(locales.CopyBackHint())
		field(core.FieldTemplate, locales.FieldCopyTemplate(), func() {
			serverInput(vm.copyTemplate).Style(s.MaxWidth(360))
		}).
			Description(locales.CopyTemplateHint())
		field("", locales.FieldSeparator(), func() {
			selectNamed(vm.separator, separatorLabel, " ", "\n").Style(s.MaxWidth(200))
		})
		field("", locales.FieldShellQuote(), func() {
			ui.Switch(vm.shellQuote, "")
		}).Style(s.Align(s.Start))
	})
	ui.WatchFunc(vm.errs.Get, func(errs, _ core.FieldErrors) {
		for _, key := range []string{core.FieldName, core.FieldHost, core.FieldPort, core.FieldUsername, core.FieldKeyPath,
			core.FieldProxyHost, core.FieldProxyPort, core.FieldRemoteDir, core.FieldFileMode, core.FieldTemplate} {
			if f := controls[key]; errs[key] != nil && f != nil && f.Valid() {
				f.Control().Focus()
				f.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})
				return
			}
		}
	}, nil)
}

// MyGo normally reveals only the caret. Keep the whole input above the footer.
func serverInput(value *ui.Signal[string]) *ui.TextInputElement {
	input := ui.TextInput(value)
	input.OnFocus(func(on bool) {
		if on {
			input.ScrollIntoView(ui.ScrollIntoViewOptions{})
		}
	})
	return input
}

func (vm *serverDraft) edited() {
	vm.revision++
	vm.saved.Set(false)
	vm.test.Set(nil)
}

func (a *App) saveServer(vm *serverDraft) {
	in, fe := vm.input()
	vm.errs.Set(fe)
	if fe != nil {
		return
	}
	vm.saving.Set(true)
	vm.formErr.Set("")
	a.ctrl.SaveProfile(in, func(res core.SaveResult, err error) {
		if a.server.Peek() != vm {
			return
		}
		vm.saving.Set(false)
		var fe core.FieldErrors
		switch {
		case errors.As(err, &fe):
			vm.errs.Set(fe)
		case err != nil:
			vm.formErr.Set(err.Error())
		default:
			next := newServerDraft(res.Profile)
			next.saved.Set(true)
			next.sessionOnly = res.SessionOnly
			a.server.Set(next)
		}
	})
}
