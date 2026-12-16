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

	errs               *ui.Signal[core.FieldErrors]
	formErr            *ui.Signal[string]
	saving, testing    *ui.Signal[bool]
	test               *ui.Signal[*sshconn.CheckResult]
	saved, sessionOnly bool
}

func authLabels() []string {
	return []string{locales.AuthPassword(), locales.AuthKey(), locales.AuthAgent()}
}

func authOf(label string) store.AuthMethod {
	switch label {
	case locales.AuthKey():
		return store.AuthKey
	case locales.AuthAgent():
		return store.AuthAgent
	}
	return store.AuthPassword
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

func proxyLabels() []string {
	return []string{locales.ProxyNone(), locales.ProxySOCKS5()}
}

func proxyOf(label string) store.ProxyType {
	if label == locales.ProxySOCKS5() {
		return store.ProxySOCKS5
	}
	return store.ProxyNone
}

func proxyLabel(t store.ProxyType) string {
	if t == store.ProxySOCKS5 {
		return locales.ProxySOCKS5()
	}
	return locales.ProxyNone()
}

func conflictLabels() []string {
	return []string{locales.ConflictRename(), locales.ConflictOverwrite(), locales.ConflictSkip()}
}

func conflictOf(label string) store.ConflictPolicy {
	switch label {
	case locales.ConflictOverwrite():
		return store.ConflictOverwrite
	case locales.ConflictSkip():
		return store.ConflictSkip
	}
	return store.ConflictRename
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

func newServerDraft(p store.Profile) *serverDraft {
	fileMode, separator := "", locales.SeparatorSpace()
	if p.FileMode >= 0 {
		fileMode = "0" + strconv.FormatInt(int64(p.FileMode), 8)
	}
	if p.CopySeparator == "\n" {
		separator = locales.SeparatorNewline()
	}
	return &serverDraft{
		p: p, name: ui.NewSignal(p.Name), host: ui.NewSignal(p.Host), port: ui.NewSignal(strconv.Itoa(p.Port)),
		username: ui.NewSignal(p.Username), auth: ui.NewSignal(authLabel(p.AuthMethod)), keyPath: ui.NewSignal(p.KeyPath),
		password: ui.NewSignal(""), passphrase: ui.NewSignal(""), proxyPass: ui.NewSignal(""),
		proxy: ui.NewSignal(proxyLabel(p.Proxy.Type)), proxyHost: ui.NewSignal(p.Proxy.Host),
		proxyPort: ui.NewSignal(strconv.Itoa(p.Proxy.Port)), proxyUsername: ui.NewSignal(p.Proxy.Username),
		remoteDir: ui.NewSignal(p.RemoteDir), createDirs: ui.NewSignal(p.CreateDirs), conflict: ui.NewSignal(conflictLabel(p.ConflictPolicy)),
		fileMode: ui.NewSignal(fileMode), copyBack: ui.NewSignal(p.CopyBack), copyTemplate: ui.NewSignal(p.CopyTemplate),
		separator: ui.NewSignal(separator), shellQuote: ui.NewSignal(p.ShellQuote),
		errs: ui.NewSignalFunc[core.FieldErrors](nil, nil), formErr: ui.NewSignal(""),
		saving: ui.NewSignal(false), testing: ui.NewSignal(false), test: ui.NewSignal[*sshconn.CheckResult](nil),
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
	p.AuthMethod = authOf(vm.auth.Peek())
	p.Proxy.Type = proxyOf(vm.proxy.Peek())
	// A disabled proxy keeps its last saved port.
	if p.Proxy.Enabled() {
		port, err := strconv.Atoi(strings.TrimSpace(vm.proxyPort.Peek()))
		if err != nil {
			fe[core.FieldProxyPort] = core.ErrPortRange
		}
		p.Proxy.Port = port
	}
	p.ConflictPolicy = conflictOf(vm.conflict.Peek())
	p.CopySeparator = " "
	if vm.separator.Peek() == locales.SeparatorNewline() {
		p.CopySeparator = "\n"
	}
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

func (a *App) serversPage() {
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		Heading(locales.ServersTitle(), 24).Style(s.Grow(1))
		primaryButton(iconPlus, locales.ServersAdd()).Style(s.FontWeight(600)).OnClick(func() {
			a.server.Set(newServerDraft(store.NewProfile()))
		})
	})
	profiles := func() []store.Profile { return a.state.Get().Profiles }
	ui.Show(func() bool { return len(profiles()) == 0 && a.server.Get() == nil }, func() {
		ui.Text(locales.ServersEmpty()).Style(s.TextColor(s.Palette.TextMuted))
	}, func() {
		ui.Row().Style(s.Gap(24), s.Align(s.Start)).Children(func() {
			ui.Column().Style(s.Width(200), s.Gap(4)).Role(ui.RoleList).Label(locales.ServersTitle()).Children(func() {
				ui.For(profiles, func(p store.Profile) int64 { return p.ID }, func(p store.Profile) {
					active := func() bool { v := a.state.Get().Active; return v != nil && v.ID == p.ID }
					selected := func() bool { vm := a.server.Get(); return vm != nil && vm.p.ID == p.ID }
					ui.Button("").Key(p.ID).Style(s.Width(s.Fill)).Selected(selected).Label(p.Name).
						Description(func() string {
							if active() {
								return locales.ServerActive()
							}
							return ""
						}).
						OnClick(func() { a.server.Set(newServerDraft(p)) }).Children(func() {
						icon(iconServer)
						ui.Text(p.Name).Style(s.SingleLine(true), s.Grow(1))
						ui.Show(active, func() { ui.Badge(locales.ServerActive()) })
					})
				})
			})
			ui.DynamicOn(a.server.Get, func(vm *serverDraft) {
				if vm != nil {
					ui.Column().Style(s.Grow(1), s.MaxWidth(620), s.Gap(12)).Children(func() { a.serverForm(vm) })
				}
			})
		})
	})
}

func (a *App) serverForm(vm *serverDraft) {
	t := s.Palette
	id := vm.p.ID
	deleteOpen := ui.NewSignal(false)
	errOf := vm.errorFor
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		Heading(func() string {
			if id == 0 {
				return locales.ServerNew()
			}
			return vm.name.Get()
		}, 18).Style(s.Grow(1))
	})
	ui.Show(func() bool { return vm.formErr.Get() != "" }, func() { ui.Text(vm.formErr).Style(s.TextColor(t.Danger)).Role(ui.RoleAlert) })
	if vm.sessionOnly {
		ui.Text(locales.SecretSessionOnly()).Style(s.TextColor(t.Warning))
	}
	ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
		primaryButton(iconSave, locales.Save()).Style(s.FontWeight(600)).Disabled(vm.saving).OnClick(func() {
			a.saveServer(vm)
		})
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
			a.ctrl.TestConnection(in, func(r sshconn.CheckResult) {
				vm.testing.Set(false)
				vm.test.Set(&r)
			})
		})
		if id != 0 {
			ui.Show(func() bool { p := a.state.Get().Active; return p == nil || p.ID != id }, func() {
				button(iconCircleDot, locales.MakeActive()).OnClick(func() { a.ctrl.SetActiveProfile(id, nil) })
			})
			iconButton(iconCopy, locales.Duplicate(), locales.Duplicate()).OnClick(func() { a.ctrl.DuplicateProfile(id, nil) })
			iconButton(iconTrash, locales.Delete(), locales.Delete()).OnClick(func() { deleteOpen.Set(true) })
		}
		if vm.saved {
			iconText(iconCheck, locales.Saved(), t.Success).Style(s.AlignSelf(s.Center)).Role(ui.RoleStatus)
		}
	})
	ui.DynamicOn(vm.test.Get, func(r *sshconn.CheckResult) {
		if r == nil {
			return
		}
		ui.Row().Style(s.Padding(10, 14), s.Radius(panelRadius), s.Background(t.Surface)).Role(ui.RoleStatus).Children(func() {
			if r.OK() {
				iconText(iconCircleCheck, locales.TestOK(r.Dir), t.Success)
			} else {
				iconText(iconCircleX, locales.TestFailed(StepText(r.Step), r.Err.Error()), t.Danger)
			}
		})
	})
	ui.Column().Style(s.Gap(12)).Children(func() {
		serverField(locales.FieldName(), func() {
			ui.TextInput(vm.name).Style(s.MaxWidth(320))
		}).Error(errOf(core.FieldName))
		serverField(locales.FieldHost(), func() {
			ui.TextInput(vm.host).Style(s.MaxWidth(320))
		}).Error(errOf(core.FieldHost))
		serverField(locales.FieldPort(), func() {
			ui.TextInput(vm.port).Style(s.MaxWidth(100))
		}).Error(errOf(core.FieldPort))
		serverField(locales.FieldUsername(), func() {
			ui.TextInput(vm.username).Style(s.MaxWidth(320))
		}).Error(errOf(core.FieldUsername))
		serverField(locales.FieldAuth(), func() {
			ui.Select(vm.auth, authLabels()).Style(s.MaxWidth(200))
		})
		ui.DynamicOn(vm.auth.Get, func(method string) {
			switch authOf(method) {
			case store.AuthPassword:
				ph := func() string { return savedHint(a.state.Get().Saved[vm.p.ID].Password) }
				serverField(locales.FieldPassword(), func() {
					ui.TextInput(vm.password).Password(true).Placeholder(ph).Style(s.MaxWidth(320))
				})
			case store.AuthKey:
				serverField(locales.FieldKeyPath(), func() {
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.TextInput(vm.keyPath).Style(s.Grow(1), s.MaxWidth(320)).Label(locales.FieldKeyPath())
						button(iconFolderOpen, locales.Browse()).Style(s.NoShrink(true)).OnClick(func() {
							if a.plat.PickFile == nil {
								return
							}
							a.plat.PickFile(func(p string) {
								if p != "" {
									vm.keyPath.Set(p)
								}
							})
						})
					})
				}).Error(errOf(core.FieldKeyPath))
				ph := func() string { return savedHint(a.state.Get().Saved[vm.p.ID].Passphrase) }
				serverField(locales.FieldPassphrase(), func() {
					ui.TextInput(vm.passphrase).Password(true).Placeholder(ph).Style(s.MaxWidth(320))
				})
			case store.AuthAgent:
				ui.Text(locales.AgentHint()).Style(s.TextColor(t.TextMuted), s.MaxWidth(420))
			}
		})
		a.proxyFields(vm)
		serverField(locales.FieldRemoteDir(), func() {
			ui.TextInput(vm.remoteDir).Style(s.MaxWidth(320))
		}).
			Description(locales.RemoteDirHint()).Error(errOf(core.FieldRemoteDir))
		serverField(locales.FieldCreateDirs(), func() {
			ui.Switch(vm.createDirs, "")
		}).Style(s.Align(s.Start))
		serverField(locales.FieldConflict(), func() {
			ui.Select(vm.conflict, conflictLabels()).Style(s.MaxWidth(200))
		})
		serverField(locales.FieldFileMode(), func() {
			ui.TextInput(vm.fileMode).Placeholder("0644").Style(s.MaxWidth(100))
		}).
			Description(locales.FileModeHint()).Error(errOf(core.FieldFileMode))
		serverField(locales.FieldCopyBack(), func() {
			ui.Switch(vm.copyBack, "")
		}).
			Style(s.Align(s.Start)).Description(locales.CopyBackHint())
		serverField(locales.FieldCopyTemplate(), func() {
			ui.TextInput(vm.copyTemplate).Style(s.MaxWidth(320))
		}).
			Description(locales.CopyTemplateHint()).Error(errOf(core.FieldTemplate))
		serverField(locales.FieldSeparator(), func() {
			ui.Select(vm.separator, []string{locales.SeparatorSpace(), locales.SeparatorNewline()}).Style(s.MaxWidth(200))
		})
		serverField(locales.FieldShellQuote(), func() {
			ui.Switch(vm.shellQuote, "")
		}).Style(s.Align(s.Start))
	})

	ui.AlertDialog(deleteOpen, func() string { return locales.DeleteServerTitle(vm.name.Get()) }, locales.DeleteServerMessage(),
		ui.AlertButton{Label: locales.Cancel()}, ui.AlertButton{Label: locales.Delete(), Destructive: true, OnClick: func() {
			a.ctrl.DeleteProfile(id, func(err error) {
				if err == nil && a.server.Peek() == vm {
					a.server.Set(nil)
				}
			})
		}})
}

func serverField(label string, control func()) *ui.FieldElement {
	return leftAlignedField(160, label, control)
}

func (a *App) proxyFields(vm *serverDraft) {
	errOf := vm.errorFor
	serverField(locales.FieldProxy(), func() {
		ui.Select(vm.proxy, proxyLabels()).Style(s.MaxWidth(200))
	}).
		Description(locales.ProxyHint())
	ui.Show(func() bool { return proxyOf(vm.proxy.Get()) == store.ProxySOCKS5 }, func() {
		serverField(locales.FieldProxyHost(), func() {
			ui.TextInput(vm.proxyHost).Style(s.MaxWidth(320))
		}).
			Error(errOf(core.FieldProxyHost))
		serverField(locales.FieldProxyPort(), func() {
			ui.TextInput(vm.proxyPort).Style(s.MaxWidth(100))
		}).
			Error(errOf(core.FieldProxyPort))
		serverField(locales.FieldProxyUsername(), func() {
			ui.TextInput(vm.proxyUsername).Style(s.MaxWidth(320))
		}).
			Description(locales.ProxyUsernameHint())
		ph := func() string { return savedHint(a.state.Get().Saved[vm.p.ID].ProxyPassword) }
		serverField(locales.FieldProxyPassword(), func() {
			ui.TextInput(vm.proxyPass).Password(true).Placeholder(ph).Style(s.MaxWidth(320))
		})
	})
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
			vm.formErr.Set(locales.SomethingWrong(err.Error()))
		default:
			next := newServerDraft(res.Profile)
			next.saved, next.sessionOnly = true, res.SessionOnly
			a.server.Set(next)
		}
	})
}
