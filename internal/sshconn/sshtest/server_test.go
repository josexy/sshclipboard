package sshtest

import (
	"os"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// The other packages' tests exercise this server's sign-ins and faults.
// What they can't check is that it renames as OpenSSH does, which the
// uploader relies on so that it never overwrites a file by accident: a
// plain rename refuses an existing name, and posix-rename replaces it.
func TestOpenSSHRenameSemantics(t *testing.T) {
	s := Start(t, Options{})
	c, err := ssh.Dial("tcp", s.Addr(), &ssh.ClientConfig{
		User: "alice", Auth: []ssh.AuthMethod{ssh.Password("secret")}, HostKeyCallback: ssh.FixedHostKey(s.HostKey()),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sc, err := sftp.NewClient(c)
	if err != nil {
		t.Fatal(err)
	}
	defer sc.Close()
	for _, n := range []string{"/a", "/b"} {
		f, err := sc.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(n))
		f.Close()
	}
	if err := sc.Rename("/a", "/b"); err == nil {
		t.Error("rename replaced an existing file")
	}
	if err := sc.PosixRename("/a", "/b"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(s.Local("/b")); string(b) != "/a" {
		t.Errorf("posix-rename left %q", b)
	}
	if err := sc.Rename("/b", "/c"); err != nil {
		t.Errorf("rename to a free name: %v", err)
	}
}
