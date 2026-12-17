package view

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/store"
)

var ctx = context.Background()

func TestSettingsPanelsFollowWindowWidth(t *testing.T) {
	f := newFake()
	f.state.Settings.StagingDir = `C:\Users\example\AppData\Roaming\SSHClipboard\staging\a-very-long-directory-name-for-staged-files`
	_, tt := newTester(t, f)
	tt.SetScale(1.25)
	click(t, tt, "Settings")
	for _, width := range []float32{1100, 1700, 860} {
		tt.Resize(width, 1000)
		upload, ok := tt.AccessByRole(ui.RoleButton, "Upload clipboard now")
		if !ok {
			t.Fatal("no header button")
		}
		for _, label := range []string{"General", "Capture", "Storage"} {
			panel, ok := tt.AccessByRole(ui.RoleGroup, label)
			if !ok || panel.Bounds.X+panel.Bounds.W != upload.Bounds.X+upload.Bounds.W {
				t.Errorf("%s at window width %.0f: panel %+v should align with header %+v", label, width, panel.Bounds, upload.Bounds)
			}
		}
		storage, _ := tt.AccessByRole(ui.RoleGroup, "Storage")
		for _, label := range []string{"Choose…", "Use default"} {
			b, ok := tt.AccessByRole(ui.RoleButton, label)
			if !ok || !inside(b.Bounds, storage.Bounds) {
				t.Errorf("%s at width %.0f outside storage panel: %+v", label, width, b.Bounds)
			}
		}
	}
}

func sprintf(format string, args ...any) string { return fmt.Sprintf(format, args...) }

// Task 11.6: each control persists through the store.
func TestSettingsPersist(t *testing.T) {
	e := newReal(t, 1000)
	tt := e.tt
	click(t, tt, "Settings")

	// Spec "Survives a crash": a toggled setting is in the database.
	click(t, tt, "Start at login")
	e.settle("start at login", func(s store.Settings) bool { return s.StartAtLogin })
	click(t, tt, "Start hidden in the tray")
	e.settle("start hidden", func(s store.Settings) bool { return s.StartHidden })
	click(t, tt, "Close to tray")
	e.settle("close to tray", func(s store.Settings) bool { return !s.CloseToTray })
	click(t, tt, "Skip confidential content")
	e.settle("confidential", func(s store.Settings) bool { return !s.ConfidentialProtection })

	click(t, tt, "Automatic")
	click(t, tt, "Manual (hotkey or tray only)")
	e.settle("capture mode", func(s store.Settings) bool { return s.CaptureMode == store.CaptureManual })

	// Spec "Switch to dark".
	click(t, tt, "Dark")
	e.settle("appearance", func(s store.Settings) bool { return s.Appearance == store.AppearanceDark })

	click(t, tt, "Errors only")
	click(t, tt, "All")
	e.settle("notifications", func(s store.Settings) bool { return s.Notifications == store.NotifyAll })

	replaceText(t, tt, "Keep at most (entries)", "50")
	tt.Key(0, ui.KeyEnter)
	e.settle("retention count", func(s store.Settings) bool { return s.RetentionCount == 50 })
	replaceText(t, tt, "Delete entries after (days)", "7")
	tt.Key(0, ui.KeyEnter)
	e.settle("retention days", func(s store.Settings) bool { return s.RetentionDays == 7 })

	e.picked = "/mnt/d/clip-staging"
	click(t, tt, "Choose…")
	e.settle("staging folder", func(s store.Settings) bool { return s.StagingDir == "/mnt/d/clip-staging" })
	click(t, tt, "Use default")
	e.settle("staging default", func(s store.Settings) bool { return s.StagingDir == "" })

	replaceText(t, tt, "Hotkey", "Ctrl+Shift+V")
	click(t, tt, "Set")
	e.settle("hotkey", func(s store.Settings) bool { return s.Hotkey == "Ctrl+Shift+V" })
	click(t, tt, "Disable")
	e.settle("hotkey off", func(s store.Settings) bool { return s.Hotkey == "" })

	e.mu.Lock()
	hooks := e.hooks
	e.mu.Unlock()
	for _, want := range []string{"login true", "appearance dark", `hotkey "Ctrl+Alt+U"→"Ctrl+Shift+V"`, `hotkey "Ctrl+Shift+V"→""`} {
		if !slices.Contains(hooks, want) {
			t.Errorf("hook %q not applied: %q", want, hooks)
		}
	}
	hasText(t, tt, "Version 0.1.0")
}

func TestLanguageSetting(t *testing.T) {
	e := newReal(t, 1000)
	click(t, e.tt, "Settings")
	current := "System"
	for _, tc := range []struct {
		label string
		lang  store.Language
	}{
		{"简体中文", store.LanguageChinese}, {"English", store.LanguageEnglish}, {"System", store.LanguageSystem},
	} {
		click(t, e.tt, current)
		click(t, e.tt, tc.label)
		e.settle("language "+tc.label, func(s store.Settings) bool {
			return s.Language == tc.lang && e.app.state.Peek().Settings.Language == tc.lang
		})
		current = tc.label
	}
}

func TestLanguageSettingRejected(t *testing.T) {
	f := newFake()
	f.state.Settings.Language = store.LanguageEnglish
	f.setErr[store.KeyLanguage] = errors.New("disk full")
	_, tt := newTester(t, f)
	click(t, tt, "Settings")
	click(t, tt, "English")
	click(t, tt, "简体中文")
	hasText(t, tt, "English")
	hasText(t, tt, "Could not save this setting: disk full")
	if tt.HasText("简体中文") || len(f.calls) != 1 {
		t.Fatalf("save rollback: %v", f.calls)
	}
	f.called(t, "SetSetting(language, zh-Hans)")
}

// Spec "Hotkey taken": an error, and the previous hotkey stays.
func TestSettingsHotkeyTaken(t *testing.T) {
	e := newReal(t, 1000)
	tt := e.tt
	click(t, tt, "Settings")
	e.hotkeyErr = errTaken
	replaceText(t, tt, "Hotkey", "Ctrl+C")
	click(t, tt, "Set")
	e.settle("hotkey kept", func(s store.Settings) bool { return s.Hotkey == store.DefaultHotkey })
	for range 20 {
		e.settle("frame", func(store.Settings) bool { return true })
		if tt.HasText("This hotkey is unavailable: another application uses it.") {
			return
		}
	}
	t.Errorf("no error shown: %q", tt.Texts())
}
