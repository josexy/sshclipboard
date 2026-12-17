package view

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/core"
	"github.com/josexy/sshclipboard/internal/sshconn"
	"github.com/josexy/sshclipboard/internal/store"
)

func switchLocale(t *testing.T, f *fakeCtrl, tt *ui.Tester, lang string) {
	t.Helper()
	f.reset()
	tt.SetLocale(lang)
	if len(f.calls) > 0 {
		t.Fatalf("switching to %s sent %d unexpected commands", lang, len(f.calls))
	}
}

func TestLocaleServerOptions(t *testing.T) {
	f := newFake()
	p := &f.state.Profiles[1]
	p.Proxy = store.Proxy{Type: store.ProxySOCKS5, Host: "localhost", Port: 1080}
	p.ConflictPolicy = store.ConflictSkip
	p.CopySeparator = "\n"
	p.KeyPath = "test.key"
	_, tt := newTester(t, f)
	defer tt.SetLocale("")
	tt.Resize(1180, 1400)
	click(t, tt, "Servers")
	click(t, tt, "prod-box")
	click(t, tt, "Password")
	click(t, tt, "Private key")
	click(t, tt, "Settings")
	switchLocale(t, f, tt, "zh-Hans")
	click(t, tt, "服务器")
	for _, s := range []string{"私钥文件", "私钥", "代理主机", "跳过", "换行"} {
		hasText(t, tt, s)
	}
	click(t, tt, "保存")
	if len(f.saved) != 1 {
		t.Fatalf("saved %d", len(f.saved))
	}
	got := f.saved[0].Profile
	if got.AuthMethod != store.AuthKey || got.Proxy != p.Proxy || got.ConflictPolicy != store.ConflictSkip || got.CopySeparator != "\n" {
		t.Errorf("unexpected saved options: %s, %s, %s, %q", got.AuthMethod, got.Proxy.Type, got.ConflictPolicy, got.CopySeparator)
	}
}

func TestLocaleSettingsOptions(t *testing.T) {
	f := newFake()
	_, tt := newTester(t, f)
	defer tt.SetLocale("")
	tt.Resize(1180, 1050)
	click(t, tt, "Settings")
	switchLocale(t, f, tt, "zh-Hans")
	click(t, tt, "自动")
	click(t, tt, "手动（仅通过快捷键或托盘）")
	f.called(t, "SetSetting(capture_mode, manual)")
	click(t, tt, "仅错误")
	click(t, tt, "全部")
	f.called(t, "SetSetting(notifications, all)")
	switchLocale(t, f, tt, "en")
	click(t, tt, "Rules")
	switchLocale(t, f, tt, "zh-Hans")
	click(t, tt, "上传")
	click(t, tt, "跳过")
	f.called(t, "SetDefaultAction(skip)")
}

func TestLocaleEditing(t *testing.T) {
	f := newFake()
	_, tt := newTester(t, f)
	defer tt.SetLocale("")
	click(t, tt, "Servers")
	click(t, tt, "Add server")
	typeInto(t, tt, "Name", "work")
	replaceText(t, tt, "Port", "70000")
	click(t, tt, "Save")
	switchLocale(t, f, tt, "zh-Hans")
	hasText(t, tt, "请输入 1 到 65535 之间的端口号")
	if name, ok := tt.AccessByRole(ui.RoleTextField, "名称"); !ok || name.Value != "work" {
		t.Fatalf("lost server draft: %+v", name)
	}
	switchLocale(t, f, tt, "en")
	hasText(t, tt, "Enter a port from 1 to 65535")
	click(t, tt, "Rules")
	click(t, tt, "Edit: Skip text")
	replaceText(t, tt, "Name", "Personal notes")
	replaceText(t, tt, "Minimum size (MB)", "bad")
	click(t, tt, "Save")
	switchLocale(t, f, tt, "zh-Hans")
	hasText(t, tt, "编辑规则")
	hasText(t, tt, "请输入数字")
	hasText(t, tt, "跳过")
	replaceText(t, tt, "大小下限 (MB)", "5")
	click(t, tt, "保存")
	if len(f.rules) != 1 || f.rules[0].Name != "Personal notes" || f.rules[0].Action != store.ActionSkip {
		t.Fatalf("lost rule edit: %+v", f.rules)
	}
	if _, ok := tt.AccessNamed("编辑：Skip text"); !ok {
		t.Error("stale rule action label")
	}
	click(t, tt, "命名")
	replaceText(t, tt, "文件模板", "{nmae}.{ext}")
	hasText(t, tt, "无法识别变量 {nmae}（位置 1）")
	switchLocale(t, f, tt, "en")
	hasText(t, tt, "{nmae} is an unknown token (position 1)")
	replaceText(t, tt, "Files Template", "{profile}_{name}.{ext}")
	switchLocale(t, f, tt, "zh-Hans")
	hasText(t, tt, "预览：dev-box_example.txt")
	if _, ok := tt.AccessNamed("保存：文件"); !ok {
		t.Error("stale naming action label")
	}
}

func TestLocaleKeepsMountedView(t *testing.T) {
	f := newFake()
	a := NewApp(f, Platform{}, nil)
	mounts := 0
	tt := ui.NewTester(func() { mounts++; a.View() }, 1180, 820)
	checkView(t, tt)
	defer tt.SetLocale("")
	for _, page := range []string{PageActivity, PageServers, PageRules, PageNaming, PageSettings} {
		a.Navigate(page)
		tt.Frame()
		switch page {
		case PageServers:
			click(t, tt, "prod-box")
		case PageRules:
			click(t, tt, "Edit: Skip text")
		}
		switchLocale(t, f, tt, "zh-Hans")
		switchLocale(t, f, tt, "en")
		if mounts != 1 || a.Page() != page {
			t.Fatalf("switch on %s mounted %d times, page %s", page, mounts, a.Page())
		}
		if page == PageRules {
			click(t, tt, "Cancel")
		}
	}
}

func TestLocaleActivity(t *testing.T) {
	f := newFake()
	a, tt, ps := newPreviewTester(t, f)
	defer tt.SetLocale("")
	tt.SetClipboard("unchanged")
	click(t, tt, "Search names and paths")
	tt.Type("text")
	click(t, tt, "Text")
	click(t, tt, "text.txt")
	n := len(f.filters)
	switchLocale(t, f, tt, "zh-Hans")
	for _, s := range []string{"上传记录", "已上传 1 个文件", "1 次失败", "远程路径", "第 1 页，共 1 页", "已跳过", "规则：Skip text"} {
		hasText(t, tt, s)
	}
	if _, ok := tt.AccessNamed("下一页"); !ok {
		t.Error("no translated pagination label")
	}
	for _, name := range []string{"重试：image.png", "操作：text.txt", "复制远程路径：report.pdf"} {
		if _, ok := tt.AccessNamed(name); !ok {
			t.Errorf("missing localized row action %q", name)
		}
	}
	if err := tt.RightClick("text.txt"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tt.Menu(), "预览") {
		t.Fatalf("menu %q", tt.Menu())
	}
	if err := tt.ChooseMenuItem("预览"); err != nil {
		t.Fatal(err)
	}
	ps.load(t, tt)
	hasText(t, tt, "空格或 Esc 关闭 · ↑↓ 浏览")
	switchLocale(t, f, tt, "en")
	hasText(t, tt, "Space or Esc to close · ↑↓ to browse")
	if body, ok := previewedText(tt, "text.txt"); !ok || body != previewText {
		t.Error("lost preview")
	}
	tt.Key(0, ui.KeyEscape)
	if selectedIndex(a) != 1 || a.activity.search.Peek() != "text" || len(f.filters) != n || !slices.Equal(f.lastFilter().Kinds, []store.Kind{store.KindText}) || tt.Clipboard() != "unchanged" {
		t.Error("language switch changed selection, filter or clipboard")
	}
	f.edit(func(s *core.State) { s.History = nil })
	tt.Frame()
	switchLocale(t, f, tt, "zh-Hans")
	hasText(t, tt, "暂无记录。复制截图或文件即可上传。")
}

func TestLocalePrompts(t *testing.T) {
	f := newFake()
	a, tt := newTester(t, f)
	defer tt.SetLocale("")
	key := &sshconn.HostKeyError{Host: "10.0.0.5", Port: 22, Key: sshtestKey(t), Known: &store.KnownHost{Fingerprint: "SHA256:oldoldold"}}
	f.edit(func(st *core.State) { st.HostKey = &core.HostKeyPrompt{ProfileID: 1, ProfileName: "dev-box", Err: key} })
	tt.Frame()
	switchLocale(t, f, tt, "zh-Hans")
	hasText(t, tt, "dev-box 的主机密钥已更改")
	hasTextContaining(t, tt, key.Known.Fingerprint)
	hasTextContaining(t, tt, key.Fingerprint())
	hasText(t, tt, "替换")
	switchLocale(t, f, tt, "en")
	hasText(t, tt, "The host key of dev-box changed")
	hasTextContaining(t, tt, "Trusted: SHA256:oldoldold")
	click(t, tt, "Cancel")
	if !slices.Equal(f.calls, []string{"DismissHostKey()"}) {
		t.Fatal("unexpected host key decision")
	}
	f.edit(func(st *core.State) {
		st.HostKey = nil
		st.SecretPrompt = &core.SecretPrompt{ProfileID: 1, ProfileName: "dev-box", Kind: "password"}
	})
	tt.Frame()
	tt.Type("first")
	switchLocale(t, f, tt, "zh-Hans")
	hasText(t, tt, "dev-box 的密码")
	if !tt.Focused("dev-box 的密码") {
		t.Fatal("lost password field focus")
	}
	tt.Type("second")
	tt.Key(0, ui.KeyEnter)
	if !slices.Equal(f.calls, []string{"ProvideSecret(1, password, firstsecond)"}) {
		t.Fatal("password draft was lost or submitted twice")
	}
	f.edit(func(st *core.State) { st.SecretPrompt = nil })
	confirmed := false
	a.AskQuit(2, func() { confirmed = true })
	tt.Frame()
	hasTextContaining(t, tt, "还有 2 项上传")
	switchLocale(t, f, tt, "en")
	hasTextContaining(t, tt, "2 uploads are in progress")
	click(t, tt, "Cancel")
	if confirmed {
		t.Error("language change confirmed quit")
	}
}

func TestLocaleMinimumWindow(t *testing.T) {
	f := newFake()
	a, tt := newTester(t, f)
	defer tt.SetLocale("")
	tt.SetScale(1.5)
	tt.Resize(860, 560)
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		for _, tc := range []struct{ lang, upload, heading, field string }{
			{"en", "Upload clipboard now", "Remote path", "Language"},
			{"zh-Hans", "立即上传剪贴板内容", "远程路径", "语言"},
		} {
			a.Navigate(PageActivity)
			tt.SetLocale(tc.lang)
			button, ok := tt.AccessByRole(ui.RoleButton, tc.upload)
			if !ok || button.Bounds.X+button.Bounds.W > 860 {
				t.Errorf("%s upload button outside the window: %+v", tc.lang, button.Bounds)
			}
			hasText(t, tt, tc.heading)
			hasText(t, tt, "image.png")
			a.Navigate(PageSettings)
			tt.Frame()
			focusByTab(t, tt, tc.field)
			tt.Key(0, ui.KeyEnter)
			hasText(t, tt, "English")
			hasText(t, tt, "简体中文")
			tt.Key(0, ui.KeyEscape)
			if !tt.Focused(tc.field) {
				t.Errorf("lost focus on %s", tc.field)
			}
		}
	}
}

func TestLocaleConnectionErrors(t *testing.T) {
	f := newFake()
	f.test = sshconn.CheckResult{Step: sshconn.StepAuth, Err: sshconn.ErrAuthRejected}
	_, tt := newTester(t, f)
	defer tt.SetLocale("")
	click(t, tt, "Servers")
	click(t, tt, "prod-box")
	click(t, tt, "Test connection")
	hasTextContaining(t, tt, "the server rejected the credentials")
	switchLocale(t, f, tt, "zh-Hans")
	hasText(t, tt, "登录时出错：服务器拒绝了登录凭据")
	f.test = sshconn.CheckResult{Step: sshconn.StepRemoteDir, Dir: "/home/alice/截图", Err: sshconn.ErrRemoteDirMissing}
	click(t, tt, "测试连接")
	hasTextContaining(t, tt, "远程文件夹 /home/alice/截图 不存在")
	switchLocale(t, f, tt, "en")
	hasTextContaining(t, tt, "The remote folder /home/alice/截图 does not exist")
}
