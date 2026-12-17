package view

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/josexy/sshclipboard/internal/core"
	"github.com/josexy/sshclipboard/internal/secret"
	"github.com/josexy/sshclipboard/internal/sshconn"
	"github.com/josexy/sshclipboard/internal/store"
)

// typeInto focuses a labelled field and types.
func typeInto(t *testing.T, tt *ui.Tester, label, text string) {
	t.Helper()
	click(t, tt, label)
	tt.Type(text)
}

// Spec "Create a profile with defaults".
func TestServersCreateWithDefaults(t *testing.T) {
	f := newFake()
	_, tt := newTester(t, f)
	click(t, tt, "Servers")
	click(t, tt, "Add server")
	hasText(t, tt, "New server")
	typeInto(t, tt, "Name", "staging")
	typeInto(t, tt, "Host", "10.0.0.7")
	typeInto(t, tt, "Username", "alice")
	click(t, tt, "Save")
	if len(f.saved) != 1 {
		t.Fatalf("saved %d", len(f.saved))
	}
	p := f.saved[0].Profile
	if p.Name != "staging" || p.Host != "10.0.0.7" || p.Username != "alice" || p.Port != 22 ||
		p.RemoteDir != "~/clipboard" || p.AuthMethod != store.AuthPassword || p.ConflictPolicy != store.ConflictRename ||
		p.FileMode != -1 || !p.CopyBack || !p.CreateDirs || p.CopySeparator != " " || p.ID != 0 {
		t.Errorf("saved %+v", p)
	}
	hasText(t, tt, "Saved")
	replaceText(t, tt, "Host", "new.example")
	if tt.HasExactText("Saved") {
		t.Error("edited server still claims it was saved")
	}
}

func TestFirstServerFromActivity(t *testing.T) {
	f := newFake()
	initial := f.State()
	f.edit(func(st *core.State) {
		st.Profiles, st.Active, st.History = nil, nil, nil
		st.Settings.ActiveProfile, st.HistoryTotal, st.Summary = 0, 0, store.Summary{}
	})
	a, tt := newTester(t, f)
	tt.Resize(860, 560)
	if upload, ok := tt.AccessByRole(ui.RoleButton, "Upload clipboard now"); !ok || !upload.Disabled {
		t.Error("upload should be disabled until a server is active")
	}
	click(t, tt, "Add server")
	if a.Page() != PageServers || !tt.Focused("Name") {
		t.Fatal("setup did not open the new profile at the name field")
	}
	tt.Type("staging")
	click(t, tt, "Activity")
	// A capture before setup finishes must not hide the setup action,
	// replace the draft, or prompt any upload.
	f.edit(func(st *core.State) {
		st.History, st.HistoryTotal = initial.History[1:2], 1
	})
	tt.Frame()
	hasText(t, tt, "text.txt")
	click(t, tt, "Add server")
	if info, ok := tt.AccessByRole(ui.RoleTextField, "Name"); !ok || info.Value != "staging" {
		t.Error("lost first server draft")
	}
	click(t, tt, "Cancel")
	hasText(t, tt, "Add your first server")
	if len(f.calls) > 0 {
		t.Fatalf("unexpected commands during setup: %q", f.calls)
	}
}

func TestServerFormAtMinimumSize(t *testing.T) {
	f := newFake()
	_, tt := newTester(t, f)
	tt.Resize(860, 560)
	click(t, tt, "Servers")
	if host, ok := tt.AccessByRole(ui.RoleTextField, "Host"); !ok || host.Value != "10.0.0.5" {
		t.Fatal("did not open the current server")
	}
	replaceText(t, tt, "Port", "70000")
	click(t, tt, "Active")
	save, _ := tt.Find("Save")
	focusByTab(t, tt, "Shell-quote paths")
	if r, ok := tt.Find("Save"); !ok || r != save || !inside(r, ui.Rect{W: 860, H: 560}) {
		t.Fatalf("save moved from %+v to %+v", save, r)
	}
	click(t, tt, "Save")
	if !tt.Focused("Port") {
		t.Fatal("the first error should reveal and focus the port field")
	}
	if r, ok := tt.Find("Enter a port from 1 to 65535"); !ok || !inside(r, ui.Rect{W: 860, H: save.Y}) {
		t.Fatalf("port error not visible: %+v", r)
	}
	replaceText(t, tt, "Port", "2222")
	tt.Key(ui.Cmd, ui.KeyS)
	if len(f.saved) != 2 || f.saved[1].Profile.Port != 2222 {
		t.Error("Ctrl+S did not save the corrected profile")
	}
}

func TestServerDraftSurvivesProgressAndNavigation(t *testing.T) {
	f := newFake()
	a, tt := newTester(t, f)
	click(t, tt, "Servers")
	click(t, tt, "Add server")
	typeInto(t, tt, "Name", "stage")
	f.edit(func(st *core.State) {
		st.Progress = map[int64]core.Progress{7: {Sent: 4, Total: 8}}
	})
	tt.Frame()
	if !tt.Focused("Name") {
		t.Fatal("updating progress took focus from the server draft")
	}
	tt.Type("-one")
	a.Navigate(PageActivity)
	tt.Frame()
	click(t, tt, "Servers")
	if field, ok := tt.AccessByRole(ui.RoleTextField, "Name"); !ok || field.Value != "stage-one" {
		t.Fatalf("name after navigating back = %q", field.Value)
	}
}

// Spec "Reject invalid profile": the invalid field shows its error.
func TestServersInvalidFields(t *testing.T) {
	f := newFake()
	_, tt := newTester(t, f)
	click(t, tt, "Servers")
	click(t, tt, "Add server")
	typeInto(t, tt, "Name", "x")
	typeInto(t, tt, "Username", "alice")
	click(t, tt, "Port")
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyBackspace)
	tt.Type("70000")
	click(t, tt, "Save")
	hasText(t, tt, "Required") // the empty host
	hasText(t, tt, "Enter a port from 1 to 65535")
	// A name another server uses.
	f.saveErr = core.FieldErrors{core.FieldName: core.ErrNameTaken}
	typeInto(t, tt, "Host", "h")
	click(t, tt, "Port")
	for range 5 {
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Type("22")
	click(t, tt, "Save")
	hasText(t, tt, "Another server already uses this name")
}

// Secrets are never shown: a stored password only says so.
func TestServersSecretsNeverPrefill(t *testing.T) {
	f := newFake()
	_, tt := newTester(t, f)
	click(t, tt, "Servers")
	// The header's select also says dev-box; the list's button has the
	// Active badge.
	click(t, tt, "Active")
	// The password field is empty, and its placeholder says one is saved.
	pw, ok := tt.AccessByRole(ui.RoleTextField, "Password")
	if !ok || pw.Value != "" || pw.Placeholder != "Saved. Type to replace it." {
		t.Fatalf("password field %+v", pw)
	}
	tt.ClickAt(ui.Point{X: pw.Bounds.X + pw.Bounds.W/2, Y: pw.Bounds.Y + pw.Bounds.H/2})
	tt.Type("new-secret")
	click(t, tt, "Save")
	in := f.saved[len(f.saved)-1]
	if !in.Password.Set || in.Password.Value != "new-secret" || in.Passphrase.Set {
		t.Errorf("secrets %+v %+v", in.Password, in.Passphrase)
	}
}

func TestServersAuthMethodSwitch(t *testing.T) {
	f := newFake()
	_, tt := newTester(t, f)
	click(t, tt, "Servers")
	click(t, tt, "prod-box")
	click(t, tt, "Password") // the select shows the method
	click(t, tt, "Private key")
	hasText(t, tt, "Private key file")
	hasText(t, tt, "Key passphrase")
	hasText(t, tt, "Browse…")
	click(t, tt, "Private key")
	click(t, tt, "SSH agent")
	hasTextContaining(t, tt, "OpenSSH Authentication Agent")
}

func TestServersTestConnectionPanel(t *testing.T) {
	f := newFake()
	f.test = sshconn.CheckResult{Dir: "/home/bob/clipboard"}
	_, tt := newTester(t, f)
	click(t, tt, "Servers")
	click(t, tt, "prod-box")
	click(t, tt, "Test connection")
	f.called(t, "TestConnection(prod-box)")
	hasText(t, tt, "Connected. Uploads go to /home/bob/clipboard")
	f.test = sshconn.CheckResult{Dir: "/home/bob/clipboard", Step: sshconn.StepRemoteDir, Err: errors.New("permission denied")}
	click(t, tt, "Test connection")
	hasText(t, tt, "Failed while checking the remote folder: permission denied")
}

func TestServersDuplicateDeleteActivate(t *testing.T) {
	f := newFake()
	_, tt := newTester(t, f)
	click(t, tt, "Servers")
	click(t, tt, "prod-box")
	click(t, tt, "Make active")
	f.called(t, "SetActiveProfile(2)")
	click(t, tt, "Duplicate")
	f.called(t, "DuplicateProfile(2)")
	click(t, tt, "Delete")
	hasText(t, tt, "Delete “prod-box”?")
	click(t, tt, "Delete") // the alert's default button comes last
	f.called(t, "DeleteProfile(2)")
}

// Spec "First connection": the key type and fingerprint, and Trust saves.
func TestServersTrustDialog(t *testing.T) {
	f := newFake()
	key := sshtestKey(t)
	f.edit(func(s *core.State) {
		s.HostKey = &core.HostKeyPrompt{ProfileID: 1, ProfileName: "dev-box",
			Err: &sshconn.HostKeyError{Host: "10.0.0.5", Port: 22, Key: key}}
	})
	_, tt := newTester(t, f)
	hasText(t, tt, "Verify dev-box")
	hasTextContaining(t, tt, "ssh-ed25519 SHA256:")
	click(t, tt, "Trust")
	f.called(t, "TrustHostKey()")
	tt.Frame()
	if tt.HasText("Verify dev-box") {
		t.Error("the dialog stayed open")
	}
}

// Spec "Changed host key": old and new fingerprints, and Replace.
func TestServersReplaceDialog(t *testing.T) {
	f := newFake()
	key := sshtestKey(t)
	f.edit(func(s *core.State) {
		s.HostKey = &core.HostKeyPrompt{ProfileID: 1, ProfileName: "dev-box",
			Err: &sshconn.HostKeyError{Host: "10.0.0.5", Port: 22, Key: key,
				Known: &store.KnownHost{Fingerprint: "SHA256:oldoldold"}}}
	})
	_, tt := newTester(t, f)
	hasText(t, tt, "The host key of dev-box changed")
	hasTextContaining(t, tt, "Trusted: SHA256:oldoldold")
	click(t, tt, "Cancel")
	f.called(t, "DismissHostKey()")
}

// Spec "Primary action color": "Add server" is filled with the terracotta
// accent in both themes.
func TestAddServerIsAccent(t *testing.T) {
	for _, dark := range []bool{false, true} {
		f := newFake()
		_, tt := newTester(t, f)
		tt.SetDark(dark)
		click(t, tt, "Servers")
		r, ok := tt.Find("Add server")
		if !ok {
			t.Fatal("no Add server")
		}
		// A point inside the button, left of its label.
		got := tt.Image().RGBAAt(int(r.X-6), int(r.Y+r.H/2))
		want := rgba(PaletteFor(dark).Theme.Accent)
		if got != want {
			t.Errorf("dark %v: button fill %v, want %v", dark, got, want)
		}
	}
}

// A SOCKS5 proxy shows its address and sign-in fields, which are saved
// with the profile; its password is a secret like the others.
func TestServersProxy(t *testing.T) {
	f := newFake()
	_, tt := newTester(t, f)
	click(t, tt, "Servers")
	click(t, tt, "Add server")
	typeInto(t, tt, "Name", "staging")
	typeInto(t, tt, "Host", "dev-box.internal")
	typeInto(t, tt, "Username", "alice")
	if tt.HasText("Proxy host") {
		t.Error("proxy fields show without a proxy")
	}
	click(t, tt, "No proxy") // the select shows the type
	click(t, tt, "SOCKS5")
	hasText(t, tt, "Proxy port")
	hasTextContaining(t, tt, "resolves the server's host name")

	// A missing host and a bad port show on their fields.
	click(t, tt, "Proxy port")
	for range 4 {
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Type("x")
	click(t, tt, "Save")
	hasText(t, tt, "Enter a port from 1 to 65535")
	click(t, tt, "Proxy port")
	tt.Key(0, ui.KeyBackspace)
	tt.Type("1081")
	click(t, tt, "Save")
	hasText(t, tt, "Required")

	typeInto(t, tt, "Proxy host", "127.0.0.1")
	typeInto(t, tt, "Proxy username", "bob")
	typeInto(t, tt, "Proxy password", "proxy-pw")
	click(t, tt, "Save")
	in := f.saved[len(f.saved)-1]
	want := store.Proxy{Type: store.ProxySOCKS5, Host: "127.0.0.1", Port: 1081, Username: "bob"}
	if in.Profile.Proxy != want || in.ProxyPassword != (core.SecretInput{Value: "proxy-pw", Set: true}) ||
		in.Password.Set {
		t.Errorf("saved proxy %+v, proxy password %+v, password %+v", in.Profile.Proxy, in.ProxyPassword, in.Password)
	}
	hasText(t, tt, "Saved")

	// Turning the proxy off hides its fields and keeps its settings.
	click(t, tt, "SOCKS5")
	click(t, tt, "No proxy")
	if tt.HasText("Proxy host") {
		t.Error("proxy fields show after turning the proxy off")
	}
	click(t, tt, "Save")
	in = f.saved[len(f.saved)-1]
	if in.Profile.Proxy.Enabled() || in.Profile.Proxy.Host != "127.0.0.1" || in.Profile.Proxy.Port != 1081 {
		t.Errorf("proxy off: %+v", in.Profile.Proxy)
	}
}

// A saved proxy password is never shown either.
func TestServersProxyPasswordNeverPrefills(t *testing.T) {
	f := newFake()
	f.edit(func(s *core.State) {
		s.Profiles[0].Proxy = store.Proxy{Type: store.ProxySOCKS5, Host: "127.0.0.1", Port: 1080, Username: "bob"}
		s.Saved[1] = core.SavedSecrets{Password: true, ProxyPassword: true}
	})
	_, tt := newTester(t, f)
	click(t, tt, "Servers")
	click(t, tt, "Active")
	pw, ok := tt.AccessByRole(ui.RoleTextField, "Proxy password")
	if !ok || pw.Value != "" || pw.Placeholder != "Saved. Type to replace it." {
		t.Fatalf("proxy password field %+v", pw)
	}
	click(t, tt, "Save")
	if in := f.saved[len(f.saved)-1]; in.ProxyPassword.Set || in.Profile.Proxy.Port != 1080 {
		t.Errorf("saved %+v", in)
	}
}

func TestServersProxyTestFailure(t *testing.T) {
	f := newFake()
	f.test = sshconn.CheckResult{Step: sshconn.StepProxy,
		Err: errors.New("SOCKS5 proxy 127.0.0.1:1080: sign-in refused: username/password authentication failed")}
	_, tt := newTester(t, f)
	click(t, tt, "Servers")
	click(t, tt, "prod-box")
	click(t, tt, "Test connection")
	hasText(t, tt, "Failed while connecting through the proxy: SOCKS5 proxy 127.0.0.1:1080: sign-in refused: username/password authentication failed")
}

// Spec "Credential store unavailable", for the proxy password.
func TestProxyPasswordPrompt(t *testing.T) {
	f := newFake()
	f.edit(func(s *core.State) {
		s.SecretPrompt = &core.SecretPrompt{ProfileID: 1, ProfileName: "dev-box", Kind: string(secret.ProxyPassword)}
	})
	_, tt := newTester(t, f)
	hasText(t, tt, "Proxy password for dev-box")
	tt.Type("proxy-pw")
	click(t, tt, "Connect")
	f.called(t, "ProvideSecret(1, proxy-password, proxy-pw)")
}
