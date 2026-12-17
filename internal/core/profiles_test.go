package core

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"

	"github.com/josexy/sshclipboard/internal/naming"
	"github.com/josexy/sshclipboard/internal/secret"
	"github.com/josexy/sshclipboard/internal/sshconn"
	"github.com/josexy/sshclipboard/internal/sshconn/sshtest"
	"github.com/josexy/sshclipboard/internal/store"
	"github.com/josexy/sshclipboard/internal/store/storetest"
	"github.com/josexy/sshclipboard/locales"
)

// Spec "In-flight uploads during a switch": the running upload finishes to
// the previous profile; new items use the new one.
func TestSwitchActiveProfileDuringUpload(t *testing.T) {
	g := newGate()
	e := newEnv(t, envOpts{open: g.open})
	prod := sshtest.Start(t, sshtest.Options{})
	e.st.KnownHosts.Put(ctx, sshconn.KnownHostOf(prod.Host, prod.Port, prod.HostKey()))
	dev := e.addProfile("dev-box", nil)
	pb := e.addProfile("prod-box", func(p *store.Profile) { p.Port = prod.Port })

	dir := t.TempDir()
	slow, next := dir+"/slow.txt", dir+"/next.txt"
	os.WriteFile(slow, []byte("first"), 0o644)
	os.WriteFile(next, []byte("second"), 0o644)
	e.cb.copy(files(slow))
	e.waitFor("uploading", func(s *State) bool { return s.Uploading == 1 })

	if err := call(t, func(d func(error)) { e.c.SetActiveProfile(pb.ID, d) }); err != nil {
		t.Fatal(err)
	}
	if s := e.c.State(); s.Active == nil || s.Active.Name != "prod-box" {
		t.Fatalf("active %+v", s.Active)
	}
	e.cb.copy(files(next))
	close(g.release)
	rows := e.settled(2)
	byName := map[string]store.HistoryEntry{}
	for _, r := range rows {
		byName[r.OriginalName] = r
	}
	if r := byName["slow.txt"]; r.Status != store.StatusUploaded || r.ProfileID != dev.ID {
		t.Errorf("in-flight entry %+v", r)
	}
	if r := byName["next.txt"]; r.Status != store.StatusUploaded || r.ProfileID != pb.ID {
		t.Errorf("new entry %+v", r)
	}
	if _, err := os.Stat(e.srv.Local("/home/alice/clipboard/slow.txt")); err != nil {
		t.Error("the in-flight upload did not reach dev-box")
	}
	if _, err := os.Stat(prod.Local("/home/alice/clipboard/next.txt")); err != nil {
		t.Error("the new item did not reach prod-box")
	}
}

// Spec "Restart keeps the active profile".
func TestRestartKeepsActiveProfile(t *testing.T) {
	e := newEnv(t, envOpts{})
	e.addProfile("dev-box", nil)
	pb := e.addProfile("prod-box", nil)
	if err := call(t, func(d func(error)) { e.c.SetActiveProfile(pb.ID, d) }); err != nil {
		t.Fatal(err)
	}
	e.c.Close()
	e.start()
	if s := e.c.State(); s.Active == nil || s.Active.Name != "prod-box" {
		t.Errorf("after restart the active profile is %+v", s.Active)
	}
}

// Spec "Delete the active profile".
func TestDeleteActiveProfile(t *testing.T) {
	e := newEnv(t, envOpts{})
	p := e.addProfile("dev-box", func(p *store.Profile) { p.AuthMethod = store.AuthPassword })
	e.sec.Set(p.ID, secret.Passphrase, "pp")
	if err := call(t, func(d func(error)) { e.c.DeleteProfile(p.ID, d) }); err != nil {
		t.Fatal(err)
	}
	s := e.c.State()
	if s.Active != nil || len(s.Profiles) != 0 || s.Settings.ActiveProfile != 0 {
		t.Errorf("state after delete: active %+v, %d profiles", s.Active, len(s.Profiles))
	}
	if len(e.creds) != 0 {
		t.Errorf("secrets left: %v", e.creds)
	}
	if _, ok, _ := e.st.KnownHosts.Get(ctx, e.srv.Host, e.srv.Port); ok {
		t.Error("the trusted host key is still there")
	}
	// Automatic uploads stop.
	e.cb.copy(image1280(t))
	if r := e.settled(1)[0]; r.Status != store.StatusSkipped || r.Error != store.ReasonNoProfile {
		t.Errorf("after deleting the active profile: %+v", r)
	}
}

func TestDuplicateProfile(t *testing.T) {
	e := newEnv(t, envOpts{})
	p := e.addProfile("dev-box", nil)
	for _, lang := range []string{"en", "zh-Hans", "en", "zh-Hans"} {
		if err := call(t, func(d func(error)) { e.c.duplicateProfile(p.ID, locales.In(lang), d) }); err != nil {
			t.Fatal(err)
		}
	}
	var names []string
	for _, q := range e.c.State().Profiles {
		names = append(names, q.Name)
		if pw, err := e.sec.Get(q.ID, secret.Password); err != nil || pw != "secret" {
			t.Errorf("%s did not retain its password", q.Name)
		}
	}
	if strings.Join(names, ",") != "dev-box,dev-box copy,dev-box copy 2,dev-box 副本,dev-box 副本 2" {
		t.Errorf("names %v", names)
	}
}

func TestSaveProfileValidation(t *testing.T) {
	st := storetest.Open(t)
	ctx := context.Background()
	sec := secret.New(memSecrets{})
	ok := store.NewProfile()
	ok.Name, ok.Host, ok.Username = "dev-box", "10.0.0.5", "alice"
	saved, err := saveProfile(ctx, st, sec, ProfileInput{Profile: ok}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Spec "Create a profile with defaults".
	if saved.Profile.Port != 22 || saved.Profile.RemoteDir != "~/clipboard" {
		t.Errorf("saved %+v", saved.Profile)
	}

	// Spec "Reject invalid profile".
	for _, c := range []struct {
		field string
		edit  func(*store.Profile)
	}{
		{FieldHost, func(p *store.Profile) { p.Host = " " }},
		{FieldPort, func(p *store.Profile) { p.Port = 70000 }},
		{FieldName, func(p *store.Profile) { p.Name = "DEV-BOX" }},
		{FieldUsername, func(p *store.Profile) { p.Username = "" }},
		{FieldKeyPath, func(p *store.Profile) { p.AuthMethod = store.AuthKey }},
		{FieldProxyHost, func(p *store.Profile) { p.Proxy.Type, p.Proxy.Host = store.ProxySOCKS5, " " }},
		{FieldProxyPort, func(p *store.Profile) {
			p.Proxy = store.Proxy{Type: store.ProxySOCKS5, Host: "proxy.lan", Port: 0}
		}},
		{FieldProxyHost, func(p *store.Profile) { p.Proxy.Type, p.Proxy.Host = "http", "proxy.lan" }},
	} {
		p := store.NewProfile()
		p.Name, p.Host, p.Username = "another", "10.0.0.7", "bob"
		c.edit(&p)
		_, err := saveProfile(ctx, st, sec, ProfileInput{Profile: p}, nil)
		fe, isFE := err.(FieldErrors)
		if !isFE || fe[c.field] == nil {
			t.Errorf("%s: got %v", c.field, err)
		}
	}
	// A traversing folder and an unknown copy token, with a translatable
	// error that counts characters, not bytes.
	p := store.NewProfile()
	p.Name, p.Host, p.Username = "x", "h", "u"
	p.RemoteDir, p.CopyTemplate = "~/clipboard/../../etc", "路径 {paht}"
	_, err = saveProfile(ctx, st, sec, ProfileInput{Profile: p}, validateTemplates)
	fe, isFE := err.(FieldErrors)
	if !isFE || fe[FieldRemoteDir] == nil || fe[FieldTemplate] == nil {
		t.Fatalf("got %v", err)
	}
	if pe, ok := fe[FieldTemplate].(*naming.ParseError); !ok || pe.Kind != naming.ErrUnknownToken || pe.Pos != 4 || pe.Token != "{paht}" {
		t.Errorf("expected a translatable error for the fourth character, got %v", fe[FieldTemplate])
	}
	p.CopyTemplate = "{path} 路径{pa"
	validateTemplates(p, fe)
	if pe, ok := fe[FieldTemplate].(*naming.ParseError); !ok || pe.Kind != naming.ErrUnbalanced || pe.Pos != 10 {
		t.Errorf("unbalanced token: %v", fe[FieldTemplate])
	}
	if list, _ := st.Profiles.List(ctx); len(list) != 1 {
		t.Errorf("invalid profiles were saved: %+v", list)
	}
}

// Spec "Secrets excluded" / "Inspect the database": after profiles with
// passwords and key passphrases are saved through the save path, no TEXT
// or BLOB column, and no byte of the database files, contains them.
func TestSecretsNeverReachTheDatabase(t *testing.T) {
	st := storetest.Open(t)
	ctx := context.Background()
	creds := memSecrets{}
	sec := secret.New(creds)

	secrets := []string{"Pa55-word-dev-box!", "key-passphrase-7Hq2", "second-pw-Zx9", "proxy-pw-Qm4!"}
	p1 := store.NewProfile()
	p1.Name, p1.Host, p1.Username = "dev-box", "10.0.0.5", "alice"
	r1, err := saveProfile(ctx, st, sec, ProfileInput{Profile: p1,
		Password: SecretInput{Value: secrets[0], Set: true}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p2 := store.NewProfile()
	p2.Name, p2.Host, p2.Username, p2.AuthMethod = "prod-box", "10.0.0.6", "bob", store.AuthKey
	p2.KeyPath = `C:\Users\alice\.ssh\id_ed25519`
	p2.Proxy = store.Proxy{Type: store.ProxySOCKS5, Host: "proxy.lan", Port: 1080, Username: "bob"}
	r2, err := saveProfile(ctx, st, sec, ProfileInput{Profile: p2,
		Passphrase: SecretInput{Value: secrets[1], Set: true}, ProxyPassword: SecretInput{Value: secrets[3], Set: true}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Editing keeps going through the same path.
	r1.Profile.RemoteDir = "~/in"
	if _, err := saveProfile(ctx, st, sec, ProfileInput{Profile: r1.Profile,
		Password: SecretInput{Value: secrets[2], Set: true}}, nil); err != nil {
		t.Fatal(err)
	}

	// The secrets are in the credential store.
	if string(creds[secret.Key(r1.Profile.ID, secret.Password)]) != secrets[2] ||
		string(creds[secret.Key(r2.Profile.ID, secret.Passphrase)]) != secrets[1] ||
		string(creds[secret.Key(r2.Profile.ID, secret.ProxyPassword)]) != secrets[3] {
		t.Fatalf("credential store %q", creds)
	}

	// Every TEXT and BLOB value of every table, read with another
	// connection as any SQLite tool would.
	db, err := sqlite.Open(ctx, st.Path(), sqlite.OpenOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tables, err := db.Query(ctx, "SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		t.Fatal(err)
	}
	cells := 0
	for _, tr := range tables.Values {
		table := tr[0].(string)
		rows, err := db.Query(ctx, `SELECT * FROM "`+table+`"`)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows.Values {
			for i, v := range row {
				var text string
				switch v := v.(type) {
				case string:
					text = v
				case []byte:
					text = string(v)
				default:
					continue
				}
				cells++
				for _, s := range secrets {
					if strings.Contains(text, s) {
						t.Errorf("%s.%s contains a secret", table, rows.Columns[i])
					}
				}
			}
		}
	}
	if cells == 0 {
		t.Fatal("scanned no text cells")
	}

	// And no byte of the files on disk.
	st.Close()
	db.Close()
	matches, _ := filepath.Glob(st.Path() + "*")
	for _, f := range matches {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range secrets {
			if bytes.Contains(b, []byte(s)) {
				t.Errorf("%s contains a secret", filepath.Base(f))
			}
		}
	}
}

// Spec "Unattended first connection": the upload waits, a notification
// asks to open the app, nothing is sent until Trust; then it resumes.
func TestFirstConnectionHiddenWindow(t *testing.T) {
	e := newEnv(t, envOpts{noTrust: true})
	e.addProfile("dev-box", nil)
	e.cb.copy(image1280(t))
	s := e.waitFor("host key prompt", func(s *State) bool { return s.HostKey != nil })
	hk := s.HostKey
	if hk.ProfileName != "dev-box" || hk.Err.Changed() || hk.Err.Fingerprint() == "" || s.Tray != TrayError {
		t.Errorf("prompt %+v tray %s", hk, s.Tray)
	}
	var shown bool
	for _, n := range e.notes.all() {
		shown = shown || (n.Kind == NoticeHostKey && n.ProfileName == "dev-box")
	}
	if !shown {
		t.Errorf("no host key notification: %+v", e.notes.all())
	}
	time.Sleep(50 * time.Millisecond)
	r := e.entries()[0]
	if r.Status != store.StatusQueued || e.srv.Written() != 0 || s.Queued != 1 {
		t.Errorf("before trust: %+v, %d bytes sent", r, e.srv.Written())
	}
	if err := call(t, func(d func(error)) { e.c.TrustHostKey(d) }); err != nil {
		t.Fatal(err)
	}
	if got := e.settled(1)[0]; got.Status != store.StatusUploaded {
		t.Errorf("after trust %+v", got)
	}
	if kh, ok, _ := e.st.KnownHosts.Get(ctx, e.srv.Host, e.srv.Port); !ok || kh.Fingerprint != hk.Err.Fingerprint() {
		t.Error("the key was not saved")
	}
	// The history row turns uploaded before the Controller publishes the
	// State without the upload, so the tray can still show uploading when
	// the prompt has closed. Wait for both.
	e.waitFor("prompt closed and tray monitoring", func(s *State) bool {
		return s.HostKey == nil && s.Tray == TrayMonitoring
	})
}

// With the window shown, the prompt opens in it; no notification.
func TestFirstConnectionVisibleWindow(t *testing.T) {
	e := newEnv(t, envOpts{noTrust: true})
	e.mu.Lock()
	e.visible = true
	e.mu.Unlock()
	e.addProfile("dev-box", nil)
	e.cb.copy(image1280(t))
	e.waitFor("host key prompt", func(s *State) bool { return s.HostKey != nil })
	for _, n := range e.notes.all() {
		if n.Kind == NoticeHostKey {
			t.Error("notified while the window is visible")
		}
	}
}

// Spec "Changed host key": uploads fail with "host key changed", and
// Replace trusts the new key.
func TestChangedHostKeyReplace(t *testing.T) {
	srv := sshtest.Start(t, sshtest.Options{})
	e := newEnv(t, envOpts{srv: srv})
	e.addProfile("dev-box", nil)
	old := sshconn.KnownHostOf(srv.Host, srv.Port, srv.HostKey())
	srv.SetHostKey(sshtest.NewSigner(t))
	e.cb.copy(image1280(t))
	r := e.settled(1)[0]
	if r.Status != store.StatusFailed || r.Error != store.ReasonHostKeyChanged || r.Attempts != 1 {
		t.Fatalf("%+v", r)
	}
	s := e.waitFor("replace prompt", func(s *State) bool { return s.HostKey != nil })
	if !s.HostKey.Err.Changed() || s.HostKey.Err.Known.Fingerprint != old.Fingerprint {
		t.Errorf("prompt %+v", s.HostKey.Err)
	}
	if err := call(t, func(d func(error)) { e.c.TrustHostKey(d) }); err != nil {
		t.Fatal(err)
	}
	if err := call(t, func(d func(error)) { e.c.Retry(r.ID, d) }); err != nil {
		t.Fatal(err)
	}
	if got := e.settled(1)[0]; got.Status != store.StatusUploaded {
		t.Errorf("after replace %+v", got)
	}
}

// A test connection to an unknown host opens the same prompt.
func TestTestConnection(t *testing.T) {
	e := newEnv(t, envOpts{noTrust: true})
	p := e.addProfile("dev-box", nil)
	ch := make(chan sshconn.CheckResult, 1)
	e.c.TestConnection(ProfileInput{Profile: p}, func(r sshconn.CheckResult) { ch <- r })
	var hk *sshconn.HostKeyError
	if r := <-ch; r.Step != sshconn.StepHostKey || !errors.As(r.Err, &hk) {
		t.Fatalf("%+v", r)
	}
	e.waitFor("prompt", func(s *State) bool { return s.HostKey != nil })
	call(t, func(d func(error)) { e.c.TrustHostKey(d) })
	// The form's typed password wins over the stored one.
	e.c.TestConnection(ProfileInput{Profile: p, Password: SecretInput{Value: "wrong", Set: true}}, func(r sshconn.CheckResult) { ch <- r })
	if r := <-ch; r.Step != sshconn.StepAuth {
		t.Errorf("typed wrong password: %+v", r)
	}
	e.c.TestConnection(ProfileInput{Profile: p}, func(r sshconn.CheckResult) { ch <- r })
	if r := <-ch; !r.OK() || r.Dir != "/home/alice/clipboard" {
		t.Errorf("%+v", r)
	}
}

// proxied starts a SOCKS5 proxy with a sign-in that alone resolves
// "dev-box.internal" to the test server, whose key is trusted under that
// name.
func proxied(t *testing.T, e *env) (*sshtest.SOCKS5, func(*store.Profile)) {
	t.Helper()
	px := sshtest.StartSOCKS5(t, sshtest.SOCKS5Options{Username: "proxy-user", Password: "proxy-pw",
		Hosts: map[string]string{"dev-box.internal": e.srv.Host}})
	if err := e.st.KnownHosts.Put(ctx, sshconn.KnownHostOf("dev-box.internal", e.srv.Port, e.srv.HostKey())); err != nil {
		t.Fatal(err)
	}
	return px, func(p *store.Profile) {
		p.Host = "dev-box.internal"
		p.Proxy = store.Proxy{Type: store.ProxySOCKS5, Host: px.Host, Port: px.Port, Username: "proxy-user"}
	}
}

// Uploads go through the profile's proxy. A proxy password the credential
// store doesn't have is asked for once, not retried, and providing it
// uploads the entry.
func TestUploadThroughProxyAsksForItsPassword(t *testing.T) {
	e := newEnv(t, envOpts{})
	px, viaProxy := proxied(t, e)
	p := e.addProfile("dev-box", viaProxy)
	if e.c.State().Saved[p.ID].ProxyPassword {
		t.Error("a proxy password is saved")
	}

	e.cb.copy(image1280(t))
	s := e.waitFor("the proxy password prompt", func(s *State) bool { return s.SecretPrompt != nil })
	if sp := s.SecretPrompt; sp.ProfileID != p.ID || sp.Kind != string(secret.ProxyPassword) {
		t.Errorf("prompt %+v", sp)
	}
	r := e.settled(1)[0]
	if r.Status != store.StatusFailed || r.Attempts != 1 || !strings.Contains(r.Error, "the proxy password of") {
		t.Fatalf("without the proxy password: %+v", r)
	}

	if err := call(t, func(d func(error)) { e.c.ProvideSecret(p.ID, secret.ProxyPassword, "proxy-pw", d) }); err != nil {
		t.Fatal(err)
	}
	r = e.settled(1)[0]
	if r.Status != store.StatusUploaded {
		t.Fatalf("after providing the proxy password: %+v", r)
	}
	if _, err := os.Stat(e.srv.Local(r.RemotePath)); err != nil {
		t.Errorf("not on the server: %v", err)
	}
	want := net.JoinHostPort("dev-box.internal", strconv.Itoa(e.srv.Port))
	if got := px.Targets(); len(got) == 0 || got[len(got)-1] != want {
		t.Errorf("the proxy connected to %q, want %q", got, want)
	}
}

// Test connection uses the proxy password typed in the form, before it is
// saved.
func TestTestConnectionThroughProxy(t *testing.T) {
	e := newEnv(t, envOpts{})
	_, viaProxy := proxied(t, e)
	p := store.NewProfile()
	p.Name, p.Port, p.Username = "dev-box", e.srv.Port, "alice"
	viaProxy(&p)
	test := func(proxyPW string) sshconn.CheckResult {
		ch := make(chan sshconn.CheckResult, 1)
		e.c.TestConnection(ProfileInput{Profile: p, Password: SecretInput{Value: "secret", Set: true},
			ProxyPassword: SecretInput{Value: proxyPW, Set: true}}, func(r sshconn.CheckResult) { ch <- r })
		select {
		case r := <-ch:
			return r
		case <-time.After(10 * time.Second):
			t.Fatal("the test did not finish")
		}
		return sshconn.CheckResult{}
	}
	if r := test("proxy-pw"); !r.OK() || r.Dir != "/home/alice/clipboard" {
		t.Errorf("result %+v", r)
	}
	if r := test("wrong"); r.Step != sshconn.StepProxy || !strings.Contains(r.Err.Error(), "authentication failed") {
		t.Errorf("wrong proxy password: %+v", r)
	}
}

// The proxy password is saved, flagged as saved, copied with Duplicate,
// and removed with the profile.
func TestProxyPasswordLifecycle(t *testing.T) {
	e := newEnv(t, envOpts{})
	_, viaProxy := proxied(t, e)
	p := store.NewProfile()
	p.Name, p.Port, p.Username = "dev-box", e.srv.Port, "alice"
	viaProxy(&p)
	ch := make(chan SaveResult, 1)
	e.c.SaveProfile(ProfileInput{Profile: p, ProxyPassword: SecretInput{Value: "proxy-pw", Set: true}},
		func(r SaveResult, err error) {
			if err != nil {
				t.Errorf("save: %v", err)
			}
			ch <- r
		})
	saved := (<-ch).Profile
	if saved.Proxy != p.Proxy {
		t.Errorf("saved proxy %+v, want %+v", saved.Proxy, p.Proxy)
	}
	if string(e.creds[secret.Key(saved.ID, secret.ProxyPassword)]) != "proxy-pw" {
		t.Errorf("credential store %q", e.creds)
	}
	if s := e.c.State(); !s.Saved[saved.ID].ProxyPassword || s.Saved[saved.ID].Password {
		t.Errorf("saved secrets %+v", s.Saved[saved.ID])
	}

	if err := call(t, func(d func(error)) { e.c.DuplicateProfile(saved.ID, d) }); err != nil {
		t.Fatal(err)
	}
	for _, q := range e.c.State().Profiles {
		if q.Proxy != p.Proxy {
			t.Errorf("%s proxy %+v", q.Name, q.Proxy)
		}
		if pw, err := e.sec.Get(q.ID, secret.ProxyPassword); err != nil || pw != "proxy-pw" {
			t.Errorf("%s proxy password %q %v", q.Name, pw, err)
		}
		if err := call(t, func(d func(error)) { e.c.DeleteProfile(q.ID, d) }); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.creds) != 0 {
		t.Errorf("secrets left: %q", e.creds)
	}
}
