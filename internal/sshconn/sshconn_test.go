package sshconn

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/josexy/sshclipboard/internal/secret"
	"github.com/josexy/sshclipboard/internal/sshconn/sshtest"
	"github.com/josexy/sshclipboard/internal/store"
)

var bg = context.Background()

// fakeSecrets is a profile's stored secrets.
type fakeSecrets map[secret.Kind]string

func (f fakeSecrets) Get(_ int64, kind secret.Kind) (string, error) {
	if v, ok := f[kind]; ok {
		return v, nil
	}
	return "", secret.ErrNotFound
}

// fakeKnown is the app's trusted keys.
type fakeKnown struct {
	mu sync.Mutex
	m  map[string]store.KnownHost
}

func (f *fakeKnown) key(host string, port int) string { return fmt.Sprintf("%s:%d", host, port) }

func (f *fakeKnown) Get(_ context.Context, host string, port int) (store.KnownHost, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	kh, ok := f.m[f.key(host, port)]
	return kh, ok, nil
}

func (f *fakeKnown) Put(kh store.KnownHost) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.m == nil {
		f.m = map[string]store.KnownHost{}
	}
	f.m[f.key(kh.Host, kh.Port)] = kh
}

// trusting returns known hosts that trust s's current key.
func trusting(s *sshtest.Server) *fakeKnown {
	k := &fakeKnown{}
	k.Put(KnownHostOf(s.Host, s.Port, s.HostKey()))
	return k
}

func target(s *sshtest.Server, method store.AuthMethod) Target {
	return Target{ProfileID: 1, Name: "dev-box", Host: s.Host, Port: s.Port, User: "alice", AuthMethod: method}
}

func pwConfig(known KnownHosts, openssh string) *Config {
	return &Config{Secrets: fakeSecrets{secret.Password: "secret"}, KnownHosts: known, OpenSSHKnownHosts: openssh}
}

func dialOK(t *testing.T, cfg *Config, tg Target) *Conn {
	t.Helper()
	c, err := cfg.Dial(bg, tg)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	if c.Home != "/home/alice" {
		t.Errorf("home %q", c.Home)
	}
	return c
}

func hostKeyErr(t *testing.T, err error) *HostKeyError {
	t.Helper()
	var hk *HostKeyError
	var de *DialError
	if !errors.As(err, &hk) || !errors.As(err, &de) || de.Step != StepHostKey {
		t.Fatalf("got %v, want a HostKeyError at the host-key step", err)
	}
	return hk
}

// writeKey writes a new ed25519 key in OpenSSH format, encrypted when
// passphrase is not empty, and returns its path and public key.
func writeKey(t *testing.T, passphrase string) (string, ssh.PublicKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var block *pem.Block
	if passphrase == "" {
		block, err = ssh.MarshalPrivateKey(priv, "test")
	} else {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(priv, "test", []byte(passphrase))
	}
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	sp, _ := ssh.NewPublicKey(pub)
	return path, sp
}

func TestAuthPassword(t *testing.T) {
	s := sshtest.Start(t, sshtest.Options{})
	dialOK(t, &Config{Secrets: fakeSecrets{secret.Password: "secret"}, KnownHosts: trusting(s)}, target(s, store.AuthPassword))
}

func TestAuthKeyboardInteractiveAnsweredWithPassword(t *testing.T) {
	s := sshtest.Start(t, sshtest.Options{KeyboardInteractive: true})
	dialOK(t, &Config{Secrets: fakeSecrets{secret.Password: "secret"}, KnownHosts: trusting(s)}, target(s, store.AuthPassword))
}

func TestAuthPasswordErrors(t *testing.T) {
	s := sshtest.Start(t, sshtest.Options{})
	_, err := (&Config{Secrets: fakeSecrets{}, KnownHosts: trusting(s)}).Dial(bg, target(s, store.AuthPassword))
	var need *SecretNeededError
	if !errors.As(err, &need) || need.Kind != secret.Password {
		t.Errorf("no stored password: %v", err)
	}
	_, err = (&Config{Secrets: fakeSecrets{secret.Password: "wrong"}, KnownHosts: trusting(s)}).Dial(bg, target(s, store.AuthPassword))
	var de *DialError
	if !errors.As(err, &de) || de.Step != StepAuth || !errors.Is(err, ErrAuthRejected) {
		t.Errorf("wrong password: %v", err)
	}
}

// Spec "Private key with passphrase": OpenSSH keys, plain and encrypted,
// and PEM keys.
func TestAuthPrivateKey(t *testing.T) {
	plain, plainPub := writeKey(t, "")
	enc, encPub := writeKey(t, "correct horse")
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	pemPath := filepath.Join(t.TempDir(), "id_ecdsa.pem")
	os.WriteFile(pemPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600)
	pemPub, _ := ssh.NewPublicKey(&key.PublicKey)
	s := sshtest.Start(t, sshtest.Options{Password: "-", AuthorizedKeys: []ssh.PublicKey{plainPub, encPub, pemPub}})

	tg := target(s, store.AuthKey)
	for _, path := range []string{plain, pemPath} {
		tg.KeyPath = path
		dialOK(t, &Config{Secrets: fakeSecrets{}, KnownHosts: trusting(s)}, tg)
	}
	tg.KeyPath = enc
	dialOK(t, &Config{Secrets: fakeSecrets{secret.Passphrase: "correct horse"}, KnownHosts: trusting(s)}, tg)
}

// Spec "Unreadable key file": the error names the file and the reason.
func TestAuthKeyErrors(t *testing.T) {
	s := sshtest.Start(t, sshtest.Options{})
	enc, _ := writeKey(t, "right")
	garbage := filepath.Join(t.TempDir(), "garbage")
	os.WriteFile(garbage, []byte("not a key"), 0o600)
	missing := filepath.Join(t.TempDir(), "nope", "id_ed25519")

	for _, c := range []struct {
		name, path string
		secrets    fakeSecrets
		reason     string
	}{
		{"missing file", missing, fakeSecrets{}, "does not exist"},
		{"unparseable", garbage, fakeSecrets{}, "not a valid private key"},
		{"wrong passphrase", enc, fakeSecrets{secret.Passphrase: "wrong"}, "passphrase is wrong"},
	} {
		tg := target(s, store.AuthKey)
		tg.KeyPath = c.path
		_, err := (&Config{Secrets: c.secrets, KnownHosts: trusting(s)}).Dial(bg, tg)
		var ke *KeyError
		var de *DialError
		if !errors.As(err, &ke) || !errors.As(err, &de) || de.Step != StepAuth {
			t.Errorf("%s: got %v, want a KeyError at the auth step", c.name, err)
			continue
		}
		if !strings.Contains(err.Error(), c.path) || !strings.Contains(err.Error(), c.reason) {
			t.Errorf("%s: message %q must name %s and %q", c.name, err, c.path, c.reason)
		}
	}

	tg := target(s, store.AuthKey)
	tg.KeyPath = enc
	_, err := (&Config{Secrets: fakeSecrets{}, KnownHosts: trusting(s)}).Dial(bg, tg)
	var need *SecretNeededError
	if !errors.As(err, &need) || need.Kind != secret.Passphrase {
		t.Errorf("encrypted key without a stored passphrase: %v", err)
	}
}

// serveAgent returns a dialer of an in-process agent holding keys.
func serveAgent(t *testing.T, keys ...any) func() (net.Conn, error) {
	ring := agent.NewKeyring()
	for _, k := range keys {
		if err := ring.Add(agent.AddedKey{PrivateKey: k}); err != nil {
			t.Fatal(err)
		}
	}
	return func() (net.Conn, error) {
		a, b := net.Pipe()
		go agent.ServeAgent(ring, b)
		return a, nil
	}
}

func TestAuthAgent(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	pub, _ := ssh.NewPublicKey(&key.PublicKey)
	s := sshtest.Start(t, sshtest.Options{Password: "-", AuthorizedKeys: []ssh.PublicKey{pub}})
	dialOK(t, &Config{Secrets: fakeSecrets{}, KnownHosts: trusting(s), DialAgent: serveAgent(t, key)}, target(s, store.AuthAgent))
}

// Spec "Agent not running".
func TestAuthAgentUnavailable(t *testing.T) {
	s := sshtest.Start(t, sshtest.Options{})
	down := func() (net.Conn, error) { return nil, errors.New("pipe not found") }
	_, err := (&Config{KnownHosts: trusting(s), DialAgent: down}).Dial(bg, target(s, store.AuthAgent))
	if !errors.Is(err, ErrAgentUnavailable) || !strings.Contains(err.Error(), "SSH agent is unavailable") {
		t.Errorf("agent down: %v", err)
	}
	_, err = (&Config{KnownHosts: trusting(s), DialAgent: serveAgent(t)}).Dial(bg, target(s, store.AuthAgent))
	if !errors.Is(err, ErrAgentNoKeys) {
		t.Errorf("empty agent: %v", err)
	}
	t.Setenv("SSH_AUTH_SOCK", "")
	if _, err := DialAgent(); err == nil {
		t.Error("DialAgent without SSH_AUTH_SOCK succeeded")
	}
}

// Spec "First connection": the key type and SHA-256 fingerprint are shown.
func TestHostKeyUnknown(t *testing.T) {
	s := sshtest.Start(t, sshtest.Options{})
	_, err := pwConfig(&fakeKnown{}, filepath.Join(t.TempDir(), "absent")).Dial(bg, target(s, store.AuthPassword))
	hk := hostKeyErr(t, err)
	if hk.Changed() || hk.KeyType() != "ssh-ed25519" || hk.Fingerprint() != ssh.FingerprintSHA256(s.HostKey()) ||
		!strings.HasPrefix(hk.Fingerprint(), "SHA256:") || hk.Host != s.Host || hk.Port != s.Port {
		t.Errorf("unknown key error %+v", hk)
	}
	// After Trust, the same key connects.
	known := &fakeKnown{}
	known.Put(hk.KnownHost())
	dialOK(t, pwConfig(known, ""), target(s, store.AuthPassword))
}

// Spec "Changed host key": the old and new fingerprints, and Replace.
func TestHostKeyChanged(t *testing.T) {
	s := sshtest.Start(t, sshtest.Options{})
	known := trusting(s)
	old := ssh.FingerprintSHA256(s.HostKey())
	s.SetHostKey(sshtest.NewSigner(t))
	_, err := pwConfig(known, "").Dial(bg, target(s, store.AuthPassword))
	hk := hostKeyErr(t, err)
	if !hk.Changed() || hk.Known.Fingerprint != old || hk.Fingerprint() != ssh.FingerprintSHA256(s.HostKey()) ||
		hk.Fingerprint() == old || !strings.Contains(hk.Error(), "host key changed") {
		t.Errorf("changed key error %+v: %v", hk, hk)
	}
	known.Put(hk.KnownHost()) // Replace
	dialOK(t, pwConfig(known, ""), target(s, store.AuthPassword))
}

// Hosts the user already trusts in OpenSSH are not prompted again; the
// file is only read.
func TestHostKeyOpenSSHKnown(t *testing.T) {
	s := sshtest.Start(t, sshtest.Options{})
	file := filepath.Join(t.TempDir(), "known_hosts")
	line := knownhosts.Line([]string{knownhosts.Normalize(s.Addr())}, s.HostKey()) + "\n"
	if err := os.WriteFile(file, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	dialOK(t, pwConfig(&fakeKnown{}, file), target(s, store.AuthPassword))
	if b, _ := os.ReadFile(file); string(b) != line {
		t.Error("the OpenSSH known_hosts file was modified")
	}

	// A different key in OpenSSH's file counts as changed.
	s.SetHostKey(sshtest.NewSigner(t))
	_, err := pwConfig(&fakeKnown{}, file).Dial(bg, target(s, store.AuthPassword))
	if hk := hostKeyErr(t, err); !hk.Changed() || !hk.FromOpenSSH {
		t.Errorf("OpenSSH mismatch %+v", hk)
	}

	// The app's own trust wins over OpenSSH's file.
	dialOK(t, pwConfig(trusting(s), file), target(s, store.AuthPassword))
}

// Spec "Successful test": success with the resolved absolute directory.
func TestCheckSuccess(t *testing.T) {
	s := sshtest.Start(t, sshtest.Options{})
	r := pwConfig(trusting(s), "").Check(bg, target(s, store.AuthPassword), "~/clipboard", true)
	if !r.OK() || r.Dir != "/home/alice/clipboard" {
		t.Fatalf("result %+v", r)
	}
	fi, err := os.Stat(s.Local("/home/alice/clipboard"))
	if err != nil || !fi.IsDir() {
		t.Error("the directory was not created")
	}
	entries, _ := os.ReadDir(s.Local("/home/alice/clipboard"))
	if len(entries) != 0 {
		t.Errorf("the probe file was left behind: %v", entries)
	}
}

// Spec "Directory not writable": failure at the remote directory step
// with the server's message.
func TestCheckNotWritable(t *testing.T) {
	s := sshtest.Start(t, sshtest.Options{})
	os.MkdirAll(s.Local("/home/alice/clipboard"), 0o755)
	s.DenyCreate(true)
	r := pwConfig(trusting(s), "").Check(bg, target(s, store.AuthPassword), "~/clipboard", true)
	if r.OK() || r.Step != StepRemoteDir || !errors.Is(r.Err, os.ErrPermission) ||
		!strings.Contains(r.Err.Error(), "permission denied") {
		t.Errorf("result %+v", r)
	}
	// And when the directory can't be created.
	r = pwConfig(trusting(s), "").Check(bg, target(s, store.AuthPassword), "/srv/new", true)
	if r.Step != StepRemoteDir || r.Dir != "/srv/new" {
		t.Errorf("mkdir denied: %+v", r)
	}
}

func TestCheckMissingDirWithoutCreate(t *testing.T) {
	s := sshtest.Start(t, sshtest.Options{})
	r := pwConfig(trusting(s), "").Check(bg, target(s, store.AuthPassword), "~/nope", false)
	if r.Step != StepRemoteDir || !errors.Is(r.Err, ErrRemoteDirMissing) {
		t.Errorf("result %+v", r)
	}
}

func TestCheckReportsEarlierSteps(t *testing.T) {
	s := sshtest.Start(t, sshtest.Options{})
	if r := pwConfig(&fakeKnown{}, "").Check(bg, target(s, store.AuthPassword), "~", true); r.Step != StepHostKey {
		t.Errorf("unknown host: %+v", r)
	}
	bad := pwConfig(trusting(s), "")
	bad.Secrets = fakeSecrets{"password": "wrong"}
	if r := bad.Check(bg, target(s, store.AuthPassword), "~", true); r.Step != StepAuth {
		t.Errorf("bad password: %+v", r)
	}
	tg := target(s, store.AuthPassword)
	s.Close()
	if r := pwConfig(trusting(s), "").Check(bg, tg, "~", true); r.Step != StepConnect {
		t.Errorf("server down: %+v", r)
	}
}

func TestResolvePath(t *testing.T) {
	for _, c := range []struct{ dir, want string }{
		{"~/clipboard", "/home/alice/clipboard"},
		{"~", "/home/alice"},
		{"clipboard/x", "/home/alice/clipboard/x"},
		{"/srv/in/", "/srv/in"},
		{".", "/home/alice"},
	} {
		if got := ResolvePath("/home/alice", c.dir); got != c.want {
			t.Errorf("ResolvePath(%q) = %q, want %q", c.dir, got, c.want)
		}
	}
}
