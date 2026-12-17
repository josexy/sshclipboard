package uploader

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"github.com/josexy/sshclipboard/internal/secret"
	"github.com/josexy/sshclipboard/internal/sshconn"
	"github.com/josexy/sshclipboard/internal/sshconn/sshtest"
	"github.com/josexy/sshclipboard/internal/store"
)

var bg = context.Background()

type pw struct{}

func (pw) Get(int64, secret.Kind) (string, error) { return "secret", nil }

type known struct {
	mu sync.Mutex
	m  map[string]store.KnownHost
}

func (k *known) Get(_ context.Context, host string, port int) (store.KnownHost, bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	kh, ok := k.m[fmt.Sprintf("%s:%d", host, port)]
	return kh, ok, nil
}

func (k *known) Put(kh store.KnownHost) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.m == nil {
		k.m = map[string]store.KnownHost{}
	}
	k.m[fmt.Sprintf("%s:%d", kh.Host, kh.Port)] = kh
}

func trust(s *sshtest.Server) *known {
	k := &known{}
	k.Put(sshconn.KnownHostOf(s.Host, s.Port, s.HostKey()))
	return k
}

// recorder collects events and lets tests wait for them.
type recorder struct {
	mu   sync.Mutex
	evs  []Event
	cond *sync.Cond
}

func newRecorder() *recorder {
	r := &recorder{}
	r.cond = sync.NewCond(&r.mu)
	return r
}

func (r *recorder) add(e Event) {
	r.mu.Lock()
	r.evs = append(r.evs, e)
	r.mu.Unlock()
	r.cond.Broadcast()
}

// final waits for a terminal event (Done, Skipped, Failed, Cancelled, or
// Parked) of a job.
func (r *recorder) final(t *testing.T, id int64) Event {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	go func() { time.Sleep(20 * time.Second); r.cond.Broadcast() }()
	r.mu.Lock()
	defer r.mu.Unlock()
	for {
		for _, e := range r.evs {
			if e.Job.HistoryID == id && e.Kind != Started && e.Kind != Progress {
				return e
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %d did not finish; events %v", id, r.kinds(id))
		}
		r.cond.Wait()
	}
}

func (r *recorder) kinds(id int64) []EventKind {
	var out []EventKind
	for _, e := range r.evs {
		if e.Job.HistoryID == id {
			out = append(out, e.Kind)
		}
	}
	return out
}

func (r *recorder) all() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Event(nil), r.evs...)
}

type env struct {
	s    *sshtest.Server
	pool *sshconn.Pool
	rec  *recorder
	u    *Uploader
	tg   sshconn.Target
}

func newEnv(t *testing.T, opts Options, k sshconn.KnownHosts) *env {
	t.Helper()
	s := sshtest.Start(t, sshtest.Options{})
	if k == nil {
		k = trust(s)
	}
	pool := sshconn.NewPool(&sshconn.Config{Secrets: pw{}, KnownHosts: k})
	t.Cleanup(pool.Shutdown)
	rec := newRecorder()
	opts.OnEvent = rec.add
	if opts.Backoff == nil {
		opts.Backoff = []time.Duration{time.Millisecond, 2 * time.Millisecond, 4 * time.Millisecond}
	}
	if opts.Jitter == nil {
		opts.Jitter = func(d time.Duration) time.Duration { return d }
	}
	u := New(pool, opts)
	t.Cleanup(u.Shutdown)
	return &env{s: s, pool: pool, rec: rec, u: u, tg: sshconn.Target{ProfileID: 1, Name: "dev-box",
		Host: s.Host, Port: s.Port, User: "alice", AuthMethod: store.AuthPassword}}
}

// localFile writes a local source file.
func localFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func (e *env) job(id int64, src, dir, name string) Job {
	return Job{HistoryID: id, CaptureID: "c", Target: e.tg, Source: src, Dir: dir, Name: name,
		Policy: store.ConflictRename, CreateDirs: true, FileMode: -1}
}

func (e *env) remote(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(e.s.Local(p))
	if err != nil {
		t.Fatalf("remote %s: %v", p, err)
	}
	return b
}

// parts lists leftover temporary files in a remote directory.
func (e *env) parts(dir string) []string {
	entries, _ := os.ReadDir(e.s.Local(dir))
	var out []string
	for _, en := range entries {
		if filepath.Ext(en.Name()) == ".part" {
			out = append(out, en.Name())
		}
	}
	return out
}

// slowSource serves n bytes per path, delay per 32 KiB read.
func slowSource(n int, delay time.Duration) func(string) (io.ReadCloser, int64, error) {
	return func(string) (io.ReadCloser, int64, error) {
		return io.NopCloser(&slowReader{left: n, delay: delay}), int64(n), nil
	}
}

type slowReader struct {
	left  int
	delay time.Duration
}

func (s *slowReader) Read(p []byte) (int, error) {
	if s.left == 0 {
		return 0, io.EOF
	}
	time.Sleep(s.delay)
	n := min(len(p), s.left, 32*1024)
	copy(p, bytes.Repeat([]byte{'x'}, n))
	s.left -= n
	return n, nil
}

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

// flaky fails the first n Gets with a timeout and counts Discards.
type flaky struct {
	Conns
	n        atomic.Int32
	discards atomic.Int32
}

func (f *flaky) Get(ctx context.Context, t sshconn.Target) (*sshconn.Conn, error) {
	if f.n.Add(-1) >= 0 {
		return nil, &sshconn.DialError{Step: sshconn.StepConnect, Err: &net.OpError{Op: "dial", Net: "tcp", Err: timeoutErr{}}}
	}
	return f.Conns.Get(ctx, t)
}

func (f *flaky) Discard(c *sshconn.Conn) { f.discards.Add(1); f.Conns.Discard(c) }

// Spec "Brief network blip": uploaded with 2 attempts.
func TestRetryAfterTimeout(t *testing.T) {
	e := newEnv(t, Options{}, nil)
	fl := &flaky{Conns: e.pool}
	fl.n.Store(1)
	e.u.conns = fl
	e.u.Enqueue(e.job(1, localFile(t, "a.txt", []byte("a")), "~", "a.txt"))
	ev := e.rec.final(t, 1)
	if ev.Kind != Done || ev.Attempt != 2 {
		t.Errorf("%+v", ev)
	}
	if fl.discards.Load() != 1 {
		t.Errorf("reconnected %d times before the retry", fl.discards.Load())
	}
	starts := 0
	for _, k := range e.rec.kinds(1) {
		if k == Started {
			starts++
		}
	}
	if starts != 2 {
		t.Errorf("%d attempts started", starts)
	}
}

// Spec "Permission denied": fails at once with the server's message.
func TestPermissionDeniedNotRetried(t *testing.T) {
	e := newEnv(t, Options{}, nil)
	e.s.DenyCreate(true)
	os.MkdirAll(e.s.Local("/home/alice/in"), 0o755)
	e.u.Enqueue(e.job(1, localFile(t, "a.txt", []byte("a")), "~/in", "a.txt"))
	ev := e.rec.final(t, 1)
	if ev.Kind != Failed || ev.Attempt != 1 || !strings.Contains(ev.Err.Error(), "permission denied") {
		t.Errorf("%+v", ev)
	}
}

// upload-history spec "Failure recorded": 4 attempts, "connection refused".
func TestConnectionRefusedFailsAfterFourAttempts(t *testing.T) {
	e := newEnv(t, Options{}, nil)
	e.s.Close()
	e.u.Enqueue(e.job(1, localFile(t, "a.txt", []byte("a")), "~", "a.txt"))
	ev := e.rec.final(t, 1)
	if ev.Kind != Failed || ev.Attempt != 4 || !sshtest.IsConnectionRefused(ev.Err) {
		t.Errorf("%+v", ev)
	}
}

func TestDefaultBackoff(t *testing.T) {
	u := New(nil, Options{})
	if len(u.opts.Backoff) != 3 || u.opts.Backoff[0] != time.Second || u.opts.Backoff[2] != 4*time.Second || u.opts.Retries != 3 {
		t.Errorf("backoff %v retries %d", u.opts.Backoff, u.opts.Retries)
	}
	for range 100 {
		if d := u.opts.Jitter(2 * time.Second); d < 2*time.Second || d > 2500*time.Millisecond {
			t.Fatalf("jitter %v", d)
		}
	}
}

func TestTransientClassification(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{&sshconn.DialError{Step: sshconn.StepConnect, Err: errors.New("refused")}, true},
		{&sshconn.DialError{Step: sshconn.StepAuth, Err: errors.New("bad")}, false},
		{&sshconn.DialError{Step: sshconn.StepHostKey, Err: &sshconn.HostKeyError{}}, false},
		{&sshconn.DialError{Step: sshconn.StepProxy, Err: errors.New("SOCKS5 proxy p:1080: connection refused")}, true},
		{&sshconn.DialError{Step: sshconn.StepProxy, Err: fmt.Errorf("SOCKS5 proxy p:1080: %w: x", sshconn.ErrProxyAuth)}, false},
		{&sshconn.DialError{Step: sshconn.StepProxy, Err: &sshconn.SecretNeededError{Kind: secret.ProxyPassword}}, false},
		{&SourceError{ErrSourceNotFound}, false},
		{sshconn.ErrRemoteDirMissing, false},
		{&os.PathError{Op: "open", Path: "/x", Err: os.ErrPermission}, false},
		{io.ErrUnexpectedEOF, true},
		{sftp.ErrSSHFxConnectionLost, true},
		{&net.OpError{Op: "read", Err: timeoutErr{}}, true},
		{context.Canceled, false},
	} {
		if got := Transient(c.err, nil); got != c.want {
			t.Errorf("Transient(%v) = %v", c.err, got)
		}
	}
}

// Spec "Burst of captures": capture order, at most two at once.
func TestFIFOAndConcurrencyCap(t *testing.T) {
	var running, peak atomic.Int32
	var mu sync.Mutex
	var order []int64
	e := newEnv(t, Options{Open: slowSource(256*1024, 10*time.Millisecond)}, nil)
	inner := e.u.opts.OnEvent
	e.u.opts.OnEvent = func(ev Event) {
		switch ev.Kind {
		case Started:
			mu.Lock()
			order = append(order, ev.Job.HistoryID)
			mu.Unlock()
			if n := running.Add(1); n > peak.Load() {
				peak.Store(n)
			}
		case Done, Failed:
			running.Add(-1)
		}
		inner(ev)
	}
	for id := int64(1); id <= 5; id++ {
		e.u.Enqueue(e.job(id, "x", "~", "f"+string(rune('0'+id))))
	}
	if e.u.InFlight() != 5 || !e.u.Busy(1) {
		t.Errorf("in flight %d", e.u.InFlight())
	}
	for id := int64(1); id <= 5; id++ {
		if ev := e.rec.final(t, id); ev.Kind != Done {
			t.Errorf("job %d: %+v", id, ev)
		}
	}
	if peak.Load() != 2 {
		t.Errorf("peak concurrency %d, want 2", peak.Load())
	}
	// A job leaves the queue just after its terminal event, which goes out
	// first so that observers never see more than two transfers at once.
	deadline := time.Now().Add(5 * time.Second)
	for e.u.InFlight() != 0 || e.u.Busy(1) {
		if time.Now().After(deadline) {
			t.Fatalf("jobs left after finishing: %d in flight", e.u.InFlight())
		}
		time.Sleep(time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	for i, id := range order {
		if id != int64(i+1) {
			t.Errorf("start order %v", order)
			break
		}
	}
}

// Spec "Cancel a large transfer": stops within a second, no file left.
func TestCancelRunningJob(t *testing.T) {
	e := newEnv(t, Options{Open: slowSource(16*1024*1024, 20*time.Millisecond), ProgressInterval: time.Millisecond}, nil)
	e.u.Enqueue(e.job(1, "x", "~/in", "big.bin"))
	// Wait until bytes flow.
	deadline := time.Now().Add(10 * time.Second)
	for {
		sent := int64(0)
		for _, ev := range e.rec.all() {
			if ev.Kind == Progress {
				sent = ev.Sent
			}
		}
		if sent > 128*1024 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no progress")
		}
		time.Sleep(10 * time.Millisecond)
	}
	start := time.Now()
	if !e.u.Cancel(1) {
		t.Fatal("unknown job")
	}
	ev := e.rec.final(t, 1)
	if ev.Kind != Cancelled || time.Since(start) > time.Second {
		t.Errorf("%+v after %v", ev, time.Since(start))
	}
	if p := e.parts("/home/alice/in"); len(p) != 0 {
		t.Errorf("temporary files left: %v", p)
	}
	if _, err := os.Stat(e.s.Local("/home/alice/in/big.bin")); err == nil {
		t.Error("a cancelled entry has its final name")
	}
}

func TestCancelQueuedJob(t *testing.T) {
	e := newEnv(t, Options{Open: slowSource(256*1024, 10*time.Millisecond)}, nil)
	for id := int64(1); id <= 3; id++ {
		e.u.Enqueue(e.job(id, "x", "~", "f"+string(rune('0'+id))))
	}
	e.u.Cancel(3)
	if ev := e.rec.final(t, 3); ev.Kind != Cancelled {
		t.Errorf("%+v", ev)
	}
	e.rec.final(t, 1)
	e.rec.final(t, 2)
	for _, k := range e.rec.kinds(3) {
		if k == Started {
			t.Error("a cancelled queued job started")
		}
	}
	if e.u.Cancel(99) {
		t.Error("cancelled an unknown job")
	}
}

// Spec "Unattended first connection": the queue waits, nothing is sent
// until the key is trusted, then it resumes in order.
func TestParkOnUnknownHostKeyAndResume(t *testing.T) {
	k := &known{}
	e := newEnv(t, Options{}, k)
	for id := int64(1); id <= 3; id++ {
		e.u.Enqueue(e.job(id, localFile(t, "a", []byte{byte('0' + id)}), "~", "f"+string(rune('0'+id))))
	}
	ev := e.rec.final(t, 1)
	var hk *sshconn.HostKeyError
	if ev.Kind != Parked || !errors.As(ev.Err, &hk) || hk.Changed() {
		t.Fatalf("%+v", ev)
	}
	time.Sleep(50 * time.Millisecond)
	if !e.u.Parked(1) || !e.u.Busy(1) || e.u.InFlight() != 3 || e.s.Written() != 0 {
		t.Errorf("parked %v busy %v inflight %d written %d", e.u.Parked(1), e.u.Busy(1), e.u.InFlight(), e.s.Written())
	}

	k.Put(hk.KnownHost()) // Trust
	start := len(e.rec.all())
	e.u.Resume(1)
	var done []int64
	deadline := time.Now().Add(10 * time.Second)
	for len(done) < 3 && time.Now().Before(deadline) {
		done = done[:0]
		for _, ev := range e.rec.all()[start:] {
			if ev.Kind == Done {
				done = append(done, ev.Job.HistoryID)
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(done) != 3 {
		t.Fatalf("done %v", done)
	}
	for id := int64(1); id <= 3; id++ {
		if got := e.remote(t, "/home/alice/f"+string(rune('0'+id))); string(got) != string(rune('0'+id)) {
			t.Errorf("file %d: %q", id, got)
		}
	}
}

// Spec "Changed host key": uploads fail with "host key changed".
func TestChangedHostKeyFails(t *testing.T) {
	s := sshtest.Start(t, sshtest.Options{})
	k := trust(s)
	e := newEnv(t, Options{}, k)
	e.tg.Port = s.Port // a server whose key k trusts differently below
	k.Put(sshconn.KnownHostOf(s.Host, s.Port, sshtest.NewSigner(t).PublicKey()))
	e.u.Enqueue(e.job(1, localFile(t, "a", []byte("a")), "~", "a"))
	ev := e.rec.final(t, 1)
	var hk *sshconn.HostKeyError
	if ev.Kind != Failed || ev.Attempt != 1 || !errors.As(ev.Err, &hk) || !hk.Changed() ||
		!strings.Contains(ev.Err.Error(), "host key changed") {
		t.Errorf("%+v", ev)
	}
}
