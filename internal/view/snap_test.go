package view

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/core"
	"github.com/josexy/sshclipboard/internal/store"
	"github.com/josexy/sshclipboard/locales"
)

// TestSnapshots writes the pages as PNGs when SNAPSHOT_DIR is set, to look
// at the layout.
func TestSnapshots(t *testing.T) {
	dir := os.Getenv("SNAPSHOT_DIR")
	if dir == "" {
		t.Skip("set SNAPSHOT_DIR to write snapshots")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	save := func(name string, img image.Image) {
		t.Helper()
		out, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(out, img); err != nil {
			out.Close()
			t.Fatal(err)
		}
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}
	}
	for _, dark := range []bool{false, true} {
		f := newFake()
		_, tt := newTester(t, f)
		if dark {
			tt.SetDark(true)
		}
		for _, page := range []string{"Activity", "Servers", "Rules", "Naming", "Settings"} {
			click(t, tt, page)
			if page == "Servers" {
				click(t, tt, "prod-box")
			}
			if page == "Activity" {
				click(t, tt, "image.png")
			}
			name := page
			if dark {
				name += "-dark"
			}
			save(name, tt.Image())
			if page == "Rules" && !dark {
				click(t, tt, "Edit: Skip large files")
				save("RuleDialog", tt.Image())
				click(t, tt, "Cancel")
			}
		}
	}
	f := newFake()
	a, tt := newTester(t, f)
	defer tt.SetLocale("")
	for _, size := range []struct {
		w, h         float32
		lang, suffix string
	}{{1100, 720, "zh-Hans", "-zh"}, {860, 560, "en", "-small"}} {
		tt.Resize(size.w, size.h)
		tt.SetLocale(size.lang)
		tt.SetScale(1.25)
		m := locales.In(size.lang)
		f.edit(func(st *core.State) {
			st.Rules = store.DefaultRules()
			st.Rules[0].ID, st.Rules[1].ID = 1, 2
			st.Rules[0].Name, st.Rules[1].Name = m.DefaultSkipText(), m.DefaultSkipLarge()
		})
		for _, page := range []string{PageActivity, PageServers, PageRules, PageNaming, PageSettings} {
			a.Navigate(page)
			tt.Frame()
			if page == PageServers {
				click(t, tt, "prod-box")
			}
			tt.MoveTo(ui.Point{})
			save(page+size.suffix, tt.Image())
			if page == PageActivity {
				click(t, tt, "report.pdf")
				tt.SetDark(true)
				save(page+size.suffix+"-dark", tt.Image())
				tt.SetDark(false)
			}
			if page == PageRules {
				click(t, tt, m.RulesAdd())
				save("rule-editor"+size.suffix, tt.Image())
				click(t, tt, m.Cancel())
			}
		}
	}
	// The README screenshots use example entries and a screenshot of
	// the app itself as a thumbnail, never the desktop or its clipboard.
	a.Navigate(PageNaming)
	tt.Resize(1100, 720)
	tt.Frame()
	a.thumbs.redraw = func(func()) {}
	a.thumbs.bitmaps["sample"] = ui.NewSignal(ui.NewBitmap(tt.Image()))
	for _, lang := range []string{"en", "zh-Hans"} {
		tt.SetLocale(lang)
		f.edit(func(st *core.State) { sampleHistory(st, locales.In(lang)) })
		a.Navigate(PageActivity)
		tt.Frame()
		click(t, tt, "release-notes.pdf")
		tt.MoveTo(ui.Point{})
		for _, dark := range []bool{false, true} {
			tt.SetDark(dark)
			name := "app-light"
			if dark {
				name = "app-dark"
			}
			if lang == "zh-Hans" {
				name += "-zh"
			}
			save(name, tt.Image())
		}
	}
	tt.SetDark(false)
	// Capture both button states at the same scale and position.
	for _, name := range []string{"monitoring-on", "monitoring-paused"} {
		tt.MoveTo(ui.Point{})
		img := tt.Image()
		right := img.Bounds().Max.X
		save(name, img.SubImage(image.Rect(right-248, 0, right, 75)))
		click(t, tt, "监听剪贴板")
	}
	tt.MoveTo(ui.Point{})
	// Earlier timestamps truncate at minimum width and fit on a wide desktop.
	tt.Resize(860, 720)
	save("activity-narrow-zh", tt.Image())
	tt.Resize(1700, 900)
	tt.SetPreferences(ui.Preferences{TextScale: 1.15})
	save("activity-wide-zh", tt.Image())
	a.plat.DefaultStaging = `C:\Users\example\AppData\Roaming\SSHClipboard\staging`
	a.Navigate(PageSettings)
	tt.Frame()
	save("settings-wide-zh", tt.Image())
	tt.SetLocale("")
	empty := newFake()
	st := empty.state
	st.Profiles, st.Active, st.Settings.ActiveProfile = nil, nil, 0
	st.History, st.HistoryTotal, st.Summary = nil, 0, store.Summary{}
	_, first := newTester(t, empty)
	first.Resize(1100, 720)
	first.SetScale(1.25)
	first.SetLocale("zh-Hans")
	defer first.SetLocale("")
	save("first-zh", first.Image())
	click(t, first, "添加服务器")
	save("first-editor-zh", first.Image())
	click(t, first, "不使用代理")
	click(t, first, "SOCKS5")
	first.Resize(860, 560)
	focusByTab(t, first, "代理密码")
	first.Advance(time.Second)
	save("proxy-small-zh", first.Image())
}

func sampleHistory(st *core.State, m locales.Messages) {
	st.History = []store.HistoryEntry{
		{OriginalName: "screenshot_20261112-153045.png", Kind: store.KindImage, ThumbPath: "sample", Size: 518 << 10, Status: store.StatusUploaded},
		{OriginalName: "artifacts.tar.gz", Kind: store.KindFile, Size: 48 << 20, Status: store.StatusUploading},
		{OriginalName: "release-notes.pdf", Kind: store.KindFile, Size: 274 << 10, Status: store.StatusUploaded},
		{OriginalName: "text.txt", Kind: store.KindText, Size: 422, Status: store.StatusSkipped, RuleName: m.DefaultSkipText()},
		{OriginalName: "config.yaml", Kind: store.KindFile, Size: 1670, Status: store.StatusFailed, Error: "permission denied"},
		{OriginalName: "benchmark.csv", Kind: store.KindFile, Size: 83 << 10, Status: store.StatusUploaded, CapturedAt: now.AddDate(0, 0, -1)},
		{OriginalName: "backup.zip", Kind: store.KindFile, Size: 148 << 20, Status: store.StatusSkipped, RuleName: m.DefaultSkipLarge(), CapturedAt: now.AddDate(0, 0, -2)},
	}
	st.HistoryTotal = len(st.History)
	st.Summary = store.Summary{Failed: 1}
	for i := range st.History {
		e := &st.History[i]
		e.ID = int64(len(st.History) - i)
		if e.CapturedAt.IsZero() {
			e.CapturedAt = now.Add(-time.Duration(i) * 4 * time.Minute)
		}
		if e.Status != store.StatusSkipped {
			e.RuleName = store.RuleDefault
			e.RemoteDir, e.RemoteName = "/srv/clips", e.OriginalName
		}
		if e.Status == store.StatusUploaded {
			e.RemotePath = e.RemoteDir + "/" + e.RemoteName
			if store.Day(e.CapturedAt) == store.Day(now) {
				st.Summary.Uploaded++
				st.Summary.Bytes += e.Size
			}
		}
	}
	st.Uploading = 1
	st.Progress = map[int64]core.Progress{st.History[1].ID: {Sent: 30 << 20, Total: 48 << 20, Speed: 3500000}}
}
