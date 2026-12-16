package view

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/core"
	"github.com/josexy/sshclipboard/internal/secret"
	"github.com/josexy/sshclipboard/internal/sshconn"
	"github.com/josexy/sshclipboard/internal/store"
	"github.com/josexy/sshclipboard/locales"
)

// Controller is what the views read and command. *core.Controller
// implements it; tests use fakes. Its methods return at once and report
// back through their done functions, on the UI thread.
type Controller interface {
	State() *core.State
	SetMonitoring(on bool, done func(error))
	CaptureNow()
	SetActiveProfile(id int64, done func(error))
	SetSetting(key string, value any, done func(error))
	SaveProfile(in core.ProfileInput, done func(core.SaveResult, error))
	DeleteProfile(id int64, done func(error))
	DuplicateProfile(id int64, done func(error))
	TestConnection(in core.ProfileInput, done func(sshconn.CheckResult))
	TrustHostKey(done func(error))
	DismissHostKey()
	DismissSecret()
	ProvideSecret(profileID int64, kind secret.Kind, value string, done func(error))
	SaveRule(r store.Rule, done func(error))
	DeleteRule(id int64, done func(error))
	MoveRule(id int64, delta int, done func(error))
	ReorderRules(ids []int64, done func(error))
	SetRuleEnabled(id int64, on bool, done func(error))
	SetDefaultAction(a store.Action, done func(error))
	SaveNaming(n store.Naming, done func(error))
	DryRun(done func([]core.DryRunResult))
	SetHistoryFilter(f store.Filter, done func(error))
	ActivityViewed()
	DismissNotice()
	Retry(id int64, done func(error))
	UploadAnyway(id int64, done func(error))
	CopyRemotePath(id int64, done func(error))
	Cancel(id int64)
	DeleteEntry(id int64, done func(error))
	ClearHistory(done func(error))
}

// Platform is what the views ask of the desktop. Every field may be nil.
type Platform struct {
	OpenFile     func(path string)
	ShowInFolder func(path string)
	// PickFile and PickFolder open the system's dialogs and report the
	// chosen path, "" when cancelled.
	PickFile   func(done func(path string))
	PickFolder func(done func(path string))
	Version    string
	// DefaultStaging is the default staging folder, shown in Settings.
	DefaultStaging string
	Now            func() time.Time
}

// Pages of the sidebar.
const (
	PageActivity = "activity"
	PageServers  = "servers"
	PageRules    = "rules"
	PageNaming   = "naming"
	PageSettings = "settings"
)

// App keeps the controller snapshot and drafts that survive page changes.
// Only the UI thread reads or writes its signals.
type App struct {
	ctrl  Controller
	plat  Platform
	state *ui.Signal[*core.State]
	page  *ui.Signal[string]

	activity activityVM
	server   *ui.Signal[*serverDraft]
	rules    rulesVM
	naming   namingVM
	settings settingsVM
	thumbs   *thumbCache
	preview  *previewLoader

	quitOpen    *ui.Signal[bool]
	quitCount   *ui.Signal[int]
	quitConfirm func()
}

// NewApp returns a view over ctrl. redraw dispatches asynchronous thumbnail
// and preview results to the UI thread.
func NewApp(ctrl Controller, plat Platform, redraw func(func())) *App {
	if plat.Now == nil {
		plat.Now = time.Now
	}
	a := &App{
		ctrl: ctrl, plat: plat, page: ui.NewSignal(PageActivity),
		state: ui.NewSignal(&core.State{}), server: ui.NewSignal[*serverDraft](nil),
		activity: newActivity(), rules: newRules(),
		thumbs: newThumbCache(redraw), preview: newPreviewLoader(redraw),
		quitOpen: ui.NewSignal(false), quitCount: ui.NewSignal(0),
	}
	a.Sync()
	return a
}

// Sync publishes the controller's latest snapshot on the window's thread.
// Reusing the same pointer, as a thumbnail callback does, wakes no readers.
func (a *App) Sync() {
	if st := a.ctrl.State(); st != nil {
		a.state.Set(st)
	}
}

func (a *App) Page() string { return a.page.Peek() }

// Navigate shows a page, as a notification's click opens Activity.
func (a *App) Navigate(page string) { a.page.Set(page) }

// AskQuit asks whether to quit while n uploads are in progress.
func (a *App) AskQuit(n int, confirm func()) {
	a.quitConfirm = confirm
	a.quitCount.Set(n)
	a.quitOpen.Set(true)
}

// View mounts the window once. Only a page change replaces the page.
func (a *App) View() {
	ApplyTheme()
	sidebar := s.LightDark(LightPalette().Sidebar, DarkPalette().Sidebar)
	ui.Watch(func() bool {
		return a.page.Get() == PageActivity && a.state.Get().ErrorBadge
	}, func(clear, _ bool) {
		if clear {
			a.ctrl.ActivityViewed()
		}
	})

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(s.Width(220), s.Background(sidebar), s.Padding(12, 8), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Padding(0, 8, 0, 8), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(iconClipboardCopy).Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.Accent))
				Heading(locales.AppName(), 20)
			})
			ui.Sidebar(a.page, func() {
				ui.SidebarItem(PageActivity, iconActivity, locales.NavActivity())
				ui.SidebarItem(PageServers, iconServer, locales.NavServers())
				ui.SidebarItem(PageRules, iconListFilter, locales.NavRules())
				ui.SidebarItem(PageNaming, iconFilePen, locales.NavNaming())
				ui.SidebarItem(PageSettings, iconSettings, locales.NavSettings())
			}).Style(s.Grow(1), s.Background(sidebar)).Label(locales.AppName())
		})
		ui.Column().Style(s.Grow(1)).Children(func() {
			a.header()
			a.banners()
			ui.DynamicOn(a.page.Get, func(page string) {
				body := s.Of(s.Grow(1), s.Padding(20, 24), s.Gap(16))
				if page == PageActivity {
					ui.Column().Key(PageActivity).Style(body).Children(a.activityPage)
					return
				}
				ui.ScrollView().Style(body).Children(func() {
					switch page {
					case PageServers:
						a.serversPage()
					case PageRules:
						a.rulesPage()
					case PageNaming:
						a.namingPage()
					case PageSettings:
						a.settingsPage()
					}
				})
			})
		})
	})
	a.prompts()
}

func (a *App) header() {
	t := s.Palette
	size := ui.Current().Size()
	// At minimum width, leave room for the status and upload action in
	// both languages. Give the extra width back to server names as we grow.
	serverWidth := func() float32 { return min(200, max(140, size.Get().Width-720)) }
	ui.Row().Style(s.Padding(10, 24), s.Gap(12), s.When(func() bool { return size.Get().Width < 920 }, s.Gap(6)), s.Align(s.Center), s.BorderColor(t.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		names := ui.NewMemoFunc(func() []string {
			st := a.state.Get()
			out := make([]string, 0, len(st.Profiles)+1)
			if st.Active == nil {
				out = append(out, locales.HeaderNoServer())
			}
			for _, p := range st.Profiles {
				out = append(out, p.Name)
			}
			return out
		}, slices.Equal[[]string])
		active := follow(func() string {
			if p := a.state.Get().Active; p != nil {
				return p.Name
			}
			return locales.HeaderNoServer()
		})
		ui.Select(active, names).Label(locales.HeaderServer()).Style(s.Width(serverWidth)).OnChange(func() {
			for _, p := range a.state.Peek().Profiles {
				if p.Name == active.Peek() {
					a.ctrl.SetActiveProfile(p.ID, nil)
					return
				}
			}
		})
		status := ui.NewMemo(func() string {
			st := a.state.Get()
			if st.Active == nil {
				return locales.ConnDisconnected()
			}
			return ConnLabel(st.Conn)
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Role(ui.RoleStatus).Label(status).Children(func() {
			ui.Column().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(func() s.Color {
				return ConnColor(a.state.Get().Conn)
			}))
			ui.Text(status).Style(s.TextColor(t.TextMuted)).Tooltip(func() string {
				if err := a.state.Get().ConnErr; err != nil {
					return locales.ConnErrorDetail(ReasonText(core.FailureReason(err)))
				}
				return ""
			})
		})
		ui.Spacer()
		on := follow(func() bool { return a.state.Get().Monitoring() })
		label := ui.Text(locales.HeaderMonitoring())
		ui.Switch(on, "").LabelledBy(label).OnChange(func() {
			a.ctrl.SetMonitoring(on.Peek(), func(err error) {
				if err != nil {
					on.Set(a.ctrl.State().Monitoring())
				}
			})
		})
		primaryButton(iconUpload, locales.HeaderUploadNow()).Style(s.FontWeight(600)).OnClick(a.ctrl.CaptureNow)
	})
}

func (a *App) banners() {
	t := s.Palette
	message := func() string {
		st := a.state.Get()
		if st.Notice != "" {
			return locales.StartupRecovered(st.Notice)
		}
		if st.LastError != "" {
			return locales.SomethingWrong(ReasonText(st.LastError))
		}
		return ""
	}
	ui.DynamicOn(message, func(msg string) {
		if msg == "" {
			return
		}
		ui.Row().Style(s.Margin(12, 24, 0, 24), s.Padding(10, 14), s.Gap(12), s.Radius(panelRadius), s.Align(s.Center),
			s.Background(t.Surface), s.BorderWidth(1), s.BorderColor(t.Warning)).Role(ui.RoleAlert).Children(func() {
			icon(iconTriangleAlert).Style(s.TextColor(t.Warning), s.NoShrink(true))
			ui.Text(msg).Style(s.Grow(1))
			ui.Button(locales.Dismiss()).OnClick(a.ctrl.DismissNotice)
		})
	})
}

// AlertButton takes a fixed label. Rebuild only the alert when the
// language changes, leaving its open state and decisions with the caller.
func localizedAlert(build func(locales.Messages)) {
	ui.DynamicOn(ui.Current().Locale, func(lang string) { build(locales.In(lang)) })
}

func (a *App) prompts() {
	localizedAlert(func(m locales.Messages) {
		ui.AlertDialog(a.quitOpen, m.QuitTitle(), func() string { return m.QuitMessage(a.quitCount.Get()) },
			ui.AlertButton{Label: m.Cancel()},
			ui.AlertButton{Label: m.Quit(), OnClick: func() {
				if a.quitConfirm != nil {
					a.quitConfirm()
				}
			}})
	})
	// Mount once per request. A progress update must not reopen a
	// dismissed prompt or replace a password being typed.
	ui.DynamicOn(func() *core.HostKeyPrompt { return a.state.Get().HostKey }, func(hk *core.HostKeyPrompt) {
		if hk == nil {
			return
		}
		e, server := hk.Err, hk.ProfileName
		open := ui.NewSignal(true)
		confirmed := false
		// Escape closes the alert without invoking a button.
		ui.Watch(open.Get, func(on, _ bool) {
			if !on && !confirmed {
				a.ctrl.DismissHostKey()
			}
		})
		localizedAlert(func(m locales.Messages) {
			var title, msg, action string
			if e.Changed() {
				title = m.HostKeyChangedTitle(server)
				msg = m.HostKeyChangedMessage(e.Known.Fingerprint, e.KeyType(), e.Fingerprint())
				action = m.Replace()
			} else {
				title = m.HostKeyTitle(server)
				msg = m.HostKeyMessage(hostPort(e.Host, e.Port), e.KeyType(), e.Fingerprint())
				action = m.Trust()
			}
			ui.AlertDialog(open, title, msg, ui.AlertButton{Label: m.Cancel()},
				ui.AlertButton{Label: action, Destructive: e.Changed(), OnClick: func() {
					confirmed = true
					a.ctrl.TrustHostKey(nil)
				}})
		})
	})
	ui.DynamicOn(func() *core.SecretPrompt { return a.state.Get().SecretPrompt }, func(sp *core.SecretPrompt) {
		if sp == nil {
			return
		}
		kind := secret.Kind(sp.Kind)
		title := func() string {
			switch kind {
			case secret.Passphrase:
				return locales.PassphrasePromptTitle(sp.ProfileName)
			case secret.ProxyPassword:
				return locales.ProxyPasswordPromptTitle(sp.ProfileName)
			}
			return locales.SecretPromptTitle(sp.ProfileName)
		}
		open, value := ui.NewSignal(true), ui.NewSignal("")
		submitted := false
		connect := func() {
			if !open.Peek() {
				return
			}
			submitted = true
			open.Set(false)
			a.ctrl.ProvideSecret(sp.ProfileID, kind, value.Peek(), nil)
			value.Set("")
		}
		ui.Watch(open.Get, func(on, _ bool) {
			if !on && !submitted {
				value.Set("")
				a.ctrl.DismissSecret()
			}
		})
		ui.Dialog(open, func(panel ui.Element) {
			panel.Label(title)
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(iconKeyRound).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent))
				Heading(title, 18)
			})
			ui.Text(locales.SecretPromptMessage()).Style(s.MaxWidth(360))
			ui.TextInput(value).Password(true).OnSubmit(connect).AutoFocus().Label(title).Style(s.Width(320))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(locales.Cancel()).OnClick(func() { open.Set(false) })
				ui.PrimaryButton(locales.Connect()).OnClick(connect)
			})
		})
	})
}
