package platform

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestDaemonLockAndUnixPeer(t *testing.T) {
	dir, err := os.MkdirTemp("", "taskos-platform-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	lock := filepath.Join(dir, "lock")
	release, err := Lock(lock)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if other, err := Lock(lock); err == nil {
		other()
		t.Fatal("second daemon lock accepted")
	}
	path := filepath.Join(dir, "s")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	done := make(chan bool, 1)
	go func() {
		c, e := l.Accept()
		if e != nil {
			done <- false
			return
		}
		defer c.Close()
		done <- PeerAllowed(c)
	}()
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if !<-done {
		t.Fatal("same-user Unix peer rejected")
	}
}
