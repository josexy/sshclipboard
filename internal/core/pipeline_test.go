package core

import (
	"os"
	"testing"
	"time"

	"github.com/josexy/sshclipboard/internal/capture"
	"github.com/josexy/sshclipboard/internal/sshconn/sshtest"
	"github.com/josexy/sshclipboard/internal/store"
	"github.com/josexy/sshclipboard/internal/store/storetest"
	"github.com/josexy/sshclipboard/locales"
)

// A captured image ends as uploaded, at the expected remote
// path, and the path is copied back.
func TestCapturedImageUploads(t *testing.T) {
	e := newEnv(t, envOpts{})
	p := e.addProfile("dev-box", nil)
	if s := e.c.State(); s.Active == nil || s.Active.ID != p.ID {
		t.Fatalf("the first profile is not active: %+v", s.Active)
	}
	e.cb.copy(image1280(t))
	rows := e.settled(1)
	r := rows[0]
	want := "/home/alice/clipboard/screenshot_20261112-153045.png"
	if r.Status != store.StatusUploaded || r.RemotePath != want || r.Kind != store.KindImage ||
		r.Width != 1280 || r.Height != 720 || r.ProfileName != "dev-box" || r.RuleName != store.RuleDefault ||
		r.Trigger != store.TriggerAuto || r.Attempts != 1 || r.SHA256 == "" || !r.Staged {
		t.Fatalf("history %+v", r)
	}
	if b, err := os.ReadFile(e.srv.Local(want)); err != nil || len(b) != int(r.Size) {
		t.Errorf("remote file: %v", err)
	}
	// Spec "Screenshot path copied back": exactly the path.
	e.waitFor("copy-back", func(*State) bool { return len(e.cb.writes()) == 1 })
	if got := e.cb.writes()[0]; got != want {
		t.Errorf("clipboard %q", got)
	}
	// The app's own write is not captured.
	s := e.waitFor("summary", func(s *State) bool { return s.Summary.Uploaded == 1 })
	if len(e.entries()) != 1 || s.Tray != TrayMonitoring || s.Queued+s.Uploading != 0 {
		t.Errorf("after copy-back: %d entries, tray %s", len(e.entries()), s.Tray)
	}
}

// capture-rules spec "Fresh install" in each language: the default rules
// skip text and large files, are named in the database's language, and
// keep their names, and history its rule names, in the other language.
func TestLocalizedDefaultRules(t *testing.T) {
	storetest.RequireSQLite(t)
	for _, tc := range []struct{ lang, other, skipText, skipLarge string }{
		{"en", "zh-Hans", "Skip text", "Skip large files"},
		{"zh-Hans", "en", "跳过文本", "跳过大文件"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			dir := t.TempDir()
			st, err := store.OpenDirWithMessages(ctx, dir, locales.In(tc.lang))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { st.Close() })
			e := newEnv(t, envOpts{st: st})
			e.addProfile("dev-box", nil)
			e.cb.copy(text("example"))
			if r := e.settled(1)[0]; r.Status != store.StatusSkipped || r.RuleName != tc.skipText {
				t.Fatal(r)
			}
			if len(e.cb.writes()) != 0 {
				t.Error("a skipped capture was copied back")
			}
			large := dir + "/large.bin"
			if err := os.WriteFile(large, nil, 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(large, 100*store.MB); err != nil {
				t.Fatal(err)
			}
			e.cb.copy(files(large))
			if r := e.settled(2)[0]; r.Status != store.StatusSkipped || r.RuleName != tc.skipLarge {
				t.Fatal(r)
			}
			e.cb.copy(image1280(t))
			if r := e.settled(3)[0]; r.Status != store.StatusUploaded || r.Kind != store.KindImage {
				t.Fatal(r)
			}
			rule := e.c.State().Rules[0]
			rule.Name = "Personal notes"
			if err := call(t, func(done func(error)) { e.c.SaveRule(rule, done) }); err != nil {
				t.Fatal(err)
			}
			e.cb.copy(text("note"))
			e.settled(4)
			again, err := store.OpenDirWithMessages(ctx, dir, locales.In(tc.other))
			if err != nil {
				t.Fatal(err)
			}
			defer again.Close()
			rules, err := again.Rules.List(ctx)
			if err != nil || len(rules) != 2 || rules[0].Name != rule.Name || rules[1].Name != tc.skipLarge {
				t.Fatalf("rules %v: %v", rules, err)
			}
			rows, _, err := again.History.Query(ctx, store.Filter{})
			if err != nil || len(rows) != 4 || rows[0].RuleName != rule.Name || rows[3].RuleName != tc.skipText {
				t.Fatalf("history %v: %v", rows, err)
			}
		})
	}
}

// capture-rules spec "No rule matches" with default skip, and folders.
func TestSkipReasons(t *testing.T) {
	e := newEnv(t, envOpts{})
	e.addProfile("dev-box", nil)
	if err := call(t, func(d func(error)) { e.c.SetDefaultAction(store.ActionSkip, d) }); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	notes := dir + "/notes.txt"
	os.WriteFile(notes, []byte("n"), 0o644)
	os.Mkdir(dir+"/assets", 0o755)
	e.cb.copy(files(notes, dir+"/assets"))
	rows := e.settled(2)
	byName := map[string]store.HistoryEntry{}
	for _, r := range rows {
		byName[r.OriginalName] = r
	}
	if r := byName["notes.txt"]; r.Status != store.StatusSkipped || r.RuleName != store.RuleDefault || r.Error != store.ReasonNoMatchingRule {
		t.Errorf("notes %+v", r)
	}
	if r := byName["assets"]; r.Status != store.StatusSkipped || r.Error != store.ReasonFolder {
		t.Errorf("assets %+v", r)
	}
}

// file-naming spec "Counter resets daily" through the pipeline: the
// counter value is stored with the history rows.
func TestCounterThroughPipeline(t *testing.T) {
	e := newEnv(t, envOpts{})
	p := e.addProfile("dev-box", nil)
	if err := call(t, func(d func(error)) {
		e.c.SaveNaming(store.Naming{Kind: store.KindFile, Template: "f_{counter}.{ext}"}, d)
	}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a, b := dir+"/a.txt", dir+"/b.txt"
	os.WriteFile(a, []byte("a"), 0o644)
	os.WriteFile(b, []byte("b"), 0o644)
	e.cb.copy(files(a, b))
	rows := e.settled(2)
	names := map[string]string{}
	for _, r := range rows {
		names[r.OriginalName] = r.RemoteName
	}
	if names["a.txt"] != "f_001.txt" || names["b.txt"] != "f_002.txt" {
		t.Errorf("names %v", names)
	}
	if v, _ := e.st.Counters.Current(ctx, p.ID, "2026-11-12"); v != 2 {
		t.Errorf("stored counter %d", v)
	}
	// Spec "Multiple files": both paths, space separated, in order.
	e.waitFor("copy-back", func(*State) bool { return len(e.cb.writes()) == 1 })
	if got := e.cb.writes()[0]; got != "/home/alice/clipboard/f_001.txt /home/alice/clipboard/f_002.txt" {
		t.Errorf("clipboard %q", got)
	}
}

// capture-rules spec "Dry run": notes.md, the rule (or default action),
// the action, and the remote path; history and the counter unchanged.
func TestDryRun(t *testing.T) {
	e := newEnv(t, envOpts{})
	p := e.addProfile("dev-box", nil)
	call(t, func(d func(error)) {
		e.c.SaveNaming(store.Naming{Kind: store.KindFile, Template: "{counter}_{name}.{ext}"}, d)
	})
	notes := t.TempDir() + "/notes.md"
	os.WriteFile(notes, []byte("# notes"), 0o644)
	// Put it on the clipboard without a change event, so nothing is
	// captured.
	e.cb.mu.Lock()
	e.cb.formats, e.cb.files = []string{capture.FormatFileList}, []string{notes}
	e.cb.mu.Unlock()

	ch := make(chan []DryRunResult, 1)
	e.c.DryRun(func(r []DryRunResult) { ch <- r })
	var res []DryRunResult
	select {
	case res = <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("no result")
	}
	if len(res) != 1 || res[0].Name != "notes.md" || res[0].RuleName != store.RuleDefault ||
		res[0].Action != store.ActionUpload || res[0].RemotePath != "~/clipboard/001_notes.md" {
		t.Fatalf("%+v", res)
	}
	if n := len(e.entries()); n != 0 {
		t.Errorf("history changed: %d entries", n)
	}
	if v, _ := e.st.Counters.Current(ctx, p.ID, "2026-11-12"); v != 0 {
		t.Errorf("the dry run advanced the counter to %d", v)
	}

	// Text: the "Skip text" rule.
	e.cb.mu.Lock()
	e.cb.formats, e.cb.files, e.cb.text = []string{capture.FormatText}, nil, "hi"
	e.cb.mu.Unlock()
	e.c.DryRun(func(r []DryRunResult) { ch <- r })
	if r := <-ch; len(r) != 1 || r[0].RuleName != "Skip text" || r[0].Action != store.ActionSkip {
		t.Errorf("%+v", r)
	}
	staged, _ := os.ReadDir(e.dataDir + "/staging")
	if len(staged) != 0 {
		t.Errorf("the dry run staged files: %v", staged)
	}
}

// Spec "Setting off": the clipboard keeps what the user copied.
func TestCopyBackOff(t *testing.T) {
	e := newEnv(t, envOpts{})
	e.addProfile("dev-box", func(p *store.Profile) { p.CopyBack = false })
	e.cb.copy(image1280(t))
	if r := e.settled(1)[0]; r.Status != store.StatusUploaded {
		t.Fatalf("%+v", r)
	}
	time.Sleep(50 * time.Millisecond)
	if w := e.cb.writes(); len(w) != 0 {
		t.Errorf("copied back %q", w)
	}
}

// Spec "User copied something else meanwhile".
func TestNewerClipboardNotReplaced(t *testing.T) {
	g := newGate()
	e := newEnv(t, envOpts{open: g.open})
	e.addProfile("dev-box", nil)
	big := t.TempDir() + "/slow-big.bin"
	os.WriteFile(big, []byte("data"), 0o644)
	e.cb.copy(files(big))
	e.waitFor("uploading", func(s *State) bool { return s.Uploading == 1 })
	e.cb.copy(text("newer text")) // skipped by "Skip text"
	e.waitFor("text recorded", func(s *State) bool { return s.HistoryTotal == 2 })
	close(g.release)
	rows := e.settled(2)
	for _, r := range rows {
		if r.OriginalName == "slow-big.bin" && (r.Status != store.StatusUploaded || r.RemotePath == "") {
			t.Errorf("history must still record the path: %+v", r)
		}
	}
	time.Sleep(50 * time.Millisecond)
	if w := e.cb.writes(); len(w) != 0 {
		t.Errorf("replaced the newer clipboard with %q", w)
	}
}

// Copy-back waits for every entry and needs at least one upload.
func TestCopyBackAfterPartialFailure(t *testing.T) {
	e := newEnv(t, envOpts{})
	e.addProfile("dev-box", nil)
	dir := t.TempDir()
	ok, gone := dir+"/ok.txt", dir+"/gone.txt"
	os.WriteFile(ok, []byte("ok"), 0o644)
	os.WriteFile(gone, []byte("x"), 0o644)
	e.cb.copy(func(f *fakeClipboard) {
		files(ok, gone)(f)
		os.Remove(gone) // deleted before its upload starts
	})
	rows := e.settled(2)
	failed := 0
	for _, r := range rows {
		if r.Status == store.StatusFailed && r.Error == store.ReasonSourceNotFound {
			failed++
		}
	}
	if failed != 1 {
		t.Errorf("rows %+v", rows)
	}
	e.waitFor("copy-back", func(*State) bool { return len(e.cb.writes()) == 1 })
	if got := e.cb.writes()[0]; got != "/home/alice/clipboard/ok.txt" {
		t.Errorf("clipboard %q", got)
	}
}

// Spec "Error notification" and "Notifications off", through the
// pipeline; and "Error state": the tray shows the error until a success
// or until Activity is viewed.
func TestNotificationsAndErrorState(t *testing.T) {
	e := newEnv(t, envOpts{})
	e.addProfile("dev-box", nil)
	e.srv.Close() // connection refused
	e.cb.copy(image1280(t))
	r := e.settled(1)[0]
	if r.Status != store.StatusFailed || r.Attempts != 4 {
		t.Fatalf("%+v", r)
	}
	var failed *Notice
	for _, n := range e.notes.all() {
		if n.Kind == NoticeFailed {
			failed = &n
		}
	}
	if failed == nil || failed.Name != "screenshot_20261112-153045.png" || failed.Err == nil || failed.HistoryID != r.ID {
		t.Fatalf("notices %+v", e.notes.all())
	}
	if !sshtest.IsConnectionRefused(failed.Err) {
		t.Errorf("expected connection refused, got %v", failed.Err)
	}
	s := e.waitFor("error tray", func(s *State) bool { return s.Tray == TrayError })
	if !s.ErrorBadge {
		t.Error("badge")
	}
	e.c.ActivityViewed()
	e.waitFor("cleared", func(s *State) bool { return s.Tray == TrayMonitoring })

	// Off: no notification, still in history and the tray.
	call(t, func(d func(error)) { e.c.SetSetting(store.KeyNotifications, store.NotifyOff, d) })
	before := len(e.notes.all())
	e.cb.copy(text("x"))
	e.c.CaptureNow()
	e.waitFor("second failure", func(s *State) bool { return s.Tray == TrayError })
	if len(e.notes.all()) != before {
		t.Errorf("notified with notifications off: %+v", e.notes.all()[before:])
	}
}

// Spec "Quit during upload": after a restart both entries are failed
// "interrupted", and Retry works.
func TestQuitDuringUpload(t *testing.T) {
	g := newGate()
	e := newEnv(t, envOpts{open: g.open})
	e.addProfile("dev-box", nil)
	dir := t.TempDir()
	a, b := dir+"/slow-a.txt", dir+"/slow-b.txt"
	os.WriteFile(a, []byte("a"), 0o644)
	os.WriteFile(b, []byte("b"), 0o644)
	e.cb.copy(files(a, b))
	e.waitFor("uploading", func(s *State) bool { return s.Uploading == 2 })
	if e.c.InFlight() != 2 {
		t.Errorf("in flight %d", e.c.InFlight())
	}
	// Quit: the transfers are cut off, not reported.
	go func() { time.Sleep(20 * time.Millisecond); close(g.release) }()
	e.c.Close()
	for _, r := range e.entries() {
		if !r.Status.Active() {
			t.Errorf("before restart %s is %s", r.OriginalName, r.Status)
		}
	}
	e.open = nil
	e.start()
	rows := e.entries()
	for _, r := range rows {
		if r.Status != store.StatusFailed || r.Error != store.ReasonInterrupted {
			t.Errorf("after restart %+v", r)
		}
	}
	if err := call(t, func(d func(error)) { e.c.Retry(rows[0].ID, d) }); err != nil {
		t.Fatal(err)
	}
	e.waitFor("retried", func(s *State) bool {
		r, _ := e.st.History.Get(ctx, rows[0].ID)
		return r.Status == store.StatusUploaded
	})
}
