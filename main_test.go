package main

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/capture"
	"github.com/josexy/sshclipboard/internal/core"
	"github.com/josexy/sshclipboard/internal/sshconn"
	"github.com/josexy/sshclipboard/internal/store"
	"github.com/josexy/sshclipboard/locales"
)

func TestSystemLanguage(t *testing.T) {
	if langs := locales.Catalog.Languages(); !slices.Equal(langs, []string{"en", "zh-Hans"}) {
		t.Fatalf("catalog order %v", langs)
	}
	for _, tc := range []struct {
		preferred []string
		want      string
	}{
		{[]string{"zh-CN"}, "设置"},
		{[]string{"zh-SG"}, "设置"},
		{[]string{"de-DE", "zh-Hans-CN", "en-US"}, "设置"},
		{[]string{"en-US", "zh-CN"}, "Settings"},
		{[]string{"zh-Hant-TW"}, "Settings"},
		{[]string{"de-DE"}, "Settings"},
		{nil, "Settings"},
	} {
		if got := systemMessages(tc.preferred).SettingsTitle(); got != tc.want {
			t.Errorf("%v: got %q, want %q", tc.preferred, got, tc.want)
		}
	}
}

func TestLanguageUpdater(t *testing.T) {
	var applied []string
	apply := languageUpdater(func(langs ...string) {
		applied = append(applied, strings.Join(langs, ","))
	})
	for _, pref := range []store.Language{store.LanguageChinese, store.LanguageChinese, store.LanguageEnglish, store.LanguageSystem, store.LanguageSystem, store.LanguageEnglish, store.LanguageChinese} {
		apply(pref)
	}
	if want := []string{"zh-Hans", "en", "", "en", "zh-Hans"}; !slices.Equal(applied, want) {
		t.Fatalf("applied %q, want %q", applied, want)
	}
}

// Task 12.2: four state icons composed from resources/icon.png.
func TestTrayIcons(t *testing.T) {
	icons, err := trayIcons(appIcon)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]core.TrayState{}
	for _, s := range []core.TrayState{core.TrayMonitoring, core.TrayPaused, core.TrayUploading, core.TrayError} {
		b := icons[s]
		img, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		if r := img.Bounds(); r.Dx() != TrayIconSize || r.Dy() != TrayIconSize {
			t.Errorf("%s is %v", s, r)
		}
		if other, dup := seen[string(b)]; dup {
			t.Errorf("%s looks like %s", s, other)
		}
		seen[string(b)] = s
	}
}

func TestTrayTooltipAndMenu(t *testing.T) {
	tt := ui.NewTester(func() {}, 100, 100)
	defer tt.Close()
	defer tt.SetLocale("")
	tt.SetLocale("en")
	dev := store.Profile{ID: 1, Name: "dev-box"}
	s := &core.State{Settings: store.Settings{Monitoring: true}, Profiles: []store.Profile{dev}, Active: &dev,
		Tray: core.TrayMonitoring}
	m := core.Tray(s)
	if got := trayTooltip(m); got != "SSHClipboard — dev-box — monitoring" {
		t.Errorf("tooltip %q", got)
	}
	var calls []string
	act := trayActions{
		setMonitoring: func(on bool) { calls = append(calls, fmt.Sprint("monitor ", on)) },
		uploadNow:     func() { calls = append(calls, "upload") },
		setActive:     func(id int64) { calls = append(calls, fmt.Sprint("active ", id)) },
		open:          func() { calls = append(calls, "open") },
		quit:          func() { calls = append(calls, "quit") },
	}
	items := trayMenu(m, act)
	var labels []string
	for _, it := range items {
		labels = append(labels, it.Label)
		if it.Click != nil {
			it.Click(it, nil)
		}
		for _, sub := range it.Submenu {
			if !sub.Checked || sub.Label != "dev-box" {
				t.Errorf("server item %+v", sub)
			}
			sub.Click(sub, nil)
		}
	}
	if got := strings.Join(labels, "|"); got != "Pause monitoring|Upload clipboard now|Servers|||Open SSHClipboard|Quit" &&
		got != "Pause monitoring|Upload clipboard now|Servers||Open SSHClipboard|Quit" {
		t.Errorf("menu %q", got)
	}
	if got := strings.Join(calls, ","); got != "monitor false,upload,active 1,open,quit" {
		t.Errorf("actions %q", got)
	}
	var shown trayPresentation
	if !shown.update(m, "en") || shown.update(m, "en") || !shown.update(m, "zh-Hans") || shown.update(m, "zh-Hans") {
		t.Fatal("tray cache missed a language change or refreshed unchanged text")
	}
	tt.SetLocale("zh-Hans")
	if got := trayTooltip(m); got != "SSHClipboard — dev-box — 正在监听" {
		t.Error(got)
	}
	items = trayMenu(m, act)
	if items[0].Label != "暂停监听" || items[1].Label != "立即上传剪贴板内容" || items[2].Label != "服务器" || items[len(items)-1].Label != "退出" {
		t.Fatal("stale tray menu")
	}
	server := items[2].Submenu[0]
	if !server.Checked || server.Label != "dev-box" {
		t.Fatal("lost active server")
	}
	calls = nil
	items[0].Click(items[0], nil)
	server.Click(server, nil)
	if strings.Join(calls, ",") != "monitor false,active 1" {
		t.Errorf("translated actions %v", calls)
	}
	tt.SetLocale("en")
	// Spec "Pause from the tray": then the item reads Resume monitoring.
	s.Settings.Monitoring, s.Tray, s.Active = false, core.TrayPaused, nil
	m = core.Tray(s)
	if items := trayMenu(m, act); items[0].Label != "Resume monitoring" {
		t.Errorf("paused menu starts with %q", items[0].Label)
	}
	if got := trayTooltip(m); got != "SSHClipboard — no server — paused" {
		t.Errorf("tooltip %q", got)
	}
	tt.SetLocale("zh-Hans")
	if trayMenu(m, act)[0].Label != "恢复监听" || trayTooltip(m) != "SSHClipboard — 未选择服务器 — 已暂停" {
		t.Error("stale paused tray text")
	}
}

// Spec "Error notification": the file name and the error.
func TestNoticeText(t *testing.T) {
	tt := ui.NewTester(func() {}, 100, 100)
	defer tt.Close()
	defer tt.SetLocale("")
	tt.SetLocale("en")
	for _, c := range []struct {
		n           core.Notice
		title, body string
	}{
		{core.Notice{Kind: core.NoticeFailed, Name: "shot.png", Err: errors.New("dial tcp: connection refused")},
			"Upload failed: shot.png", "dial tcp: connection refused"},
		{core.Notice{Kind: core.NoticeUploaded, Name: "shot.png", RemotePath: "/home/alice/clipboard/shot.png"},
			"Uploaded shot.png", "/home/alice/clipboard/shot.png"},
		{core.Notice{Kind: core.NoticeHostKey, ProfileName: "dev-box"}, "Verify dev-box",
			"Open SSHClipboard to check the server's host key. Uploads wait until then."},
		{core.Notice{Kind: core.NoticeStillRunning}, "SSHClipboard is still running",
			"It keeps uploading from the tray. To quit, choose Quit in the tray menu."},
	} {
		title, body := noticeText(c.n)
		if title != c.title || body != c.body {
			t.Errorf("%d: %q / %q", c.n.Kind, title, body)
		}
	}
	tt.SetLocale("zh-Hans")
	for _, tc := range []struct {
		n           core.Notice
		title, body string
	}{
		{core.Notice{Kind: core.NoticeFailed, Name: "shot.png", Err: errors.New("dial tcp: connection refused")}, "上传失败：shot.png", "dial tcp: connection refused"},
		{core.Notice{Kind: core.NoticeFailed, Name: "图片.png", Err: fmt.Errorf("test: %w", sshconn.ErrRemoteDirMissing)}, "上传失败：图片.png", "远程目录不存在"},
		{core.Notice{Kind: core.NoticeUploaded, Name: "图片.png", RemotePath: "/home/alice/截图/图片.png"}, "已上传 图片.png", "/home/alice/截图/图片.png"},
		{core.Notice{Kind: core.NoticeHostKey, ProfileName: "dev-box"}, "验证 dev-box", "请打开 SSHClipboard 核对服务器的主机密钥。验证通过后才会继续上传。"},
		{core.Notice{Kind: core.NoticeStillRunning}, "SSHClipboard 仍在运行", "应用已隐藏到托盘并继续上传。如需退出，请在托盘菜单中选择「退出」。"},
	} {
		title, body := noticeText(tc.n)
		if title != tc.title || body != tc.body {
			t.Errorf("%d: %q / %q", tc.n.Kind, title, body)
		}
	}
}

func TestTooLarge(t *testing.T) {
	if err := tooLarge(errors.New("mygo: clipboard representation exceeds 64 MiB")); !errors.Is(err, capture.ErrTooLarge) {
		t.Errorf("%v", err)
	}
	if err := tooLarge(errors.New("busy")); errors.Is(err, capture.ErrTooLarge) {
		t.Error("an unrelated error is too large")
	}
	if tooLarge(nil) != nil {
		t.Error("nil")
	}
}

// The window shown when the data comes from a newer version.
func TestFatalView(t *testing.T) {
	err := &store.NewerSchemaError{Found: 5, Supported: 1}
	tt := ui.NewTester(fatalView(err), 560, 220)
	defer tt.Close()
	defer tt.SetLocale("")
	for _, tc := range []struct{ lang, reason, found, supported string }{
		{"en", "created by a newer version", "schema version 5", "up to 1"},
		{"zh-Hans", "更高版本", "架构版本为 5", "支持版本 1"},
	} {
		tt.SetLocale(tc.lang)
		msg := strings.Join(tt.Texts(), " ")
		for _, s := range []string{"SSHClipboard", tc.reason, tc.found, tc.supported} {
			if !strings.Contains(msg, s) {
				t.Errorf("missing %q in %q", s, msg)
			}
		}
	}
}
