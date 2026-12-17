package view

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/core"
	"github.com/josexy/sshclipboard/internal/sshconn"
)

// The desktop creates the view before Controller.Start publishes the
// first settings, server and history. Tray changes must also arrive
// without being mistaken for commands from the user.
func TestShellLateSnapshot(t *testing.T) {
	f := newFake()
	initial := f.State()
	f.edit(func(st *core.State) { *st = core.State{} })
	_, tt := newTester(t, f)
	hasText(t, tt, "No server")
	f.edit(func(st *core.State) { *st = *initial })
	tt.Frame()
	hasText(t, tt, "dev-box")
	hasText(t, tt, "image.png")
	f.edit(func(st *core.State) {
		st.Settings.Monitoring = false
		st.Active = &st.Profiles[1]
	})
	tt.Frame()
	hasText(t, tt, "prod-box")
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "Monitoring"); !ok || sw.Checked {
		t.Error("tray pause did not turn off the monitoring switch")
	}
	if len(f.calls) != 0 || len(f.filters) != 0 {
		t.Errorf("publishing the snapshot sent commands %v, filters %v", f.calls, f.filters)
	}
}

func TestShellPromptDismissal(t *testing.T) {
	f := newFake()
	_, tt := newTester(t, f)
	key := sshtestKey(t)
	f.edit(func(st *core.State) {
		st.HostKey = &core.HostKeyPrompt{ProfileID: 1, ProfileName: "dev-box",
			Err: &sshconn.HostKeyError{Host: "10.0.0.5", Port: 22, Key: key}}
	})
	tt.Frame()
	hasText(t, tt, "Verify dev-box")
	tt.Key(0, ui.KeyEscape)
	if !slices.Equal(f.calls, []string{"DismissHostKey()"}) {
		t.Fatalf("Escape on host key triggered %v", f.calls)
	}
	f.reset()
	f.edit(func(st *core.State) {
		st.SecretPrompt = &core.SecretPrompt{ProfileID: 1, ProfileName: "dev-box", Kind: "password"}
	})
	tt.Frame()
	tt.Type("discard")
	f.edit(func(st *core.State) { st.Uploading++ })
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if !slices.Equal(f.calls, []string{"DismissSecret()"}) {
		t.Fatal("unexpected commands on credential dismissal")
	}
	f.reset()
	f.edit(func(st *core.State) {
		st.SecretPrompt = &core.SecretPrompt{ProfileID: 2, ProfileName: "prod-box", Kind: "password"}
	})
	tt.Frame()
	tt.Type("fresh")
	tt.Key(0, ui.KeyEnter)
	if !slices.Equal(f.calls, []string{"ProvideSecret(2, password, fresh)"}) {
		t.Fatal("a new prompt must submit only its own input, once")
	}
}

// Task 11.1: every page opens from the sidebar with the header kept, and
// the header commands the Controller.
func TestShellNavigatesEveryPage(t *testing.T) {
	f := newFake()
	a, tt := newTester(t, f)
	hasText(t, tt, "Activity")
	for _, page := range []struct{ item, heading, id string }{
		{"Servers", "Servers", PageServers},
		{"Rules", "Rules", PageRules},
		{"Naming", "File names", PageNaming},
		{"Settings", "Settings", PageSettings},
		{"Activity", "Activity", PageActivity},
	} {
		click(t, tt, page.item)
		if a.Page() != page.id {
			t.Errorf("clicking %s shows %s", page.item, a.Page())
		}
		hasText(t, tt, page.heading)
		// Spec "Navigate to Rules": the header stays visible.
		hasText(t, tt, "Upload clipboard now")
		hasText(t, tt, "Monitoring")
		hasText(t, tt, "Connected")
	}
}

func TestShellHeader(t *testing.T) {
	f := newFake()
	_, tt := newTester(t, f)
	hasText(t, tt, "dev-box")
	// The icon-only toggle keeps a stable accessible name.
	click(t, tt, "Monitoring")
	f.called(t, "SetMonitoring(false)")
	tt.Frame()
	if info, ok := tt.AccessByRole(ui.RoleSwitch, "Monitoring"); !ok || info.Checked {
		t.Error("the switch still shows monitoring on")
	}
	click(t, tt, "Monitoring")
	f.called(t, "SetMonitoring(true)")

	click(t, tt, "Upload now")
	f.called(t, "CaptureNow()")

	// The active server select.
	click(t, tt, "dev-box")
	click(t, tt, "prod-box")
	f.called(t, "SetActiveProfile(2)")
}

func TestHeaderMonitoringIcon(t *testing.T) {
	f := newFake()
	_, tt := newTester(t, f)
	defer tt.SetLocale("")
	tt.Resize(860, 560)
	check := func(name, tip string, on bool) {
		t.Helper()
		toggle, ok := tt.AccessByRole(ui.RoleSwitch, name)
		if !ok || toggle.Checked != on || toggle.Description != tip || toggle.Bounds.W > 44 {
			t.Fatalf("unexpected monitoring button: %+v", toggle)
		}
	}
	check("Monitoring", "Monitoring clipboard · Click to pause", true)
	focusByTab(t, tt, "Monitoring")
	tt.Key(0, ui.KeySpace)
	f.called(t, "SetMonitoring(false)")
	check("Monitoring", "Monitoring paused · Click to resume", false)
	switchLocale(t, f, tt, "zh-Hans")
	check("监听剪贴板", "监听已暂停 · 点击恢复", false)
	if !tt.Focused("监听剪贴板") {
		t.Fatal("icon change lost keyboard focus")
	}
	tt.Key(0, ui.KeyEnter)
	f.called(t, "SetMonitoring(true)")
	check("监听剪贴板", "正在监听剪贴板 · 点击暂停", true)
	if upload, ok := tt.AccessByRole(ui.RoleButton, "立即上传剪贴板内容"); !ok || upload.Description != "立即上传剪贴板内容（Ctrl+Alt+U）" {
		t.Errorf("upload button lost its full name or shortcut: %+v", upload)
	}
	click(t, tt, "立即上传")
	f.called(t, "CaptureNow()")
}

func TestShellNoServerAndBanner(t *testing.T) {
	f := newFake()
	f.edit(func(s *core.State) {
		s.Active, s.Settings.ActiveProfile = nil, 0
		s.Conn = sshconn.StatusDisconnected
		s.Notice = `C:\Users\alice\AppData\Roaming\SSHClipboard\sshclipboard.db.corrupt-20261112-153045`
	})
	_, tt := newTester(t, f)
	hasText(t, tt, "No server")
	hasText(t, tt, "Not connected")
	hasTextContaining(t, tt, "sshclipboard.db.corrupt-20261112-153045")
	click(t, tt, "Dismiss")
	f.called(t, "DismissNotice()")
}

// Spec "Quit with uploads in progress": the app asks first.
func TestQuitConfirmation(t *testing.T) {
	f := newFake()
	a, tt := newTester(t, f)
	quit := false
	a.AskQuit(2, func() { quit = true })
	tt.Frame()
	hasText(t, tt, "Quit while uploading?")
	hasTextContaining(t, tt, "2 uploads are in progress")
	click(t, tt, "Cancel")
	if quit {
		t.Fatal("Cancel quit")
	}
	a.AskQuit(1, func() { quit = true })
	tt.Frame()
	hasTextContaining(t, tt, "1 upload is in progress")
	click(t, tt, "Quit")
	if !quit {
		t.Error("Quit did not confirm")
	}
}
