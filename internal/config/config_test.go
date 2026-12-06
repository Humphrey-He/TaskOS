package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestTokenPersistenceAndPrivateMode(t *testing.T) {
	c := Config{DataDir: t.TempDir()}
	a, err := c.Token(true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.Token(false)
	if err != nil || a != b || len(a) != 64 {
		t.Fatal("unstable token")
	}
	if runtime.GOOS == "linux" {
		info, _ := os.Stat(filepath.Join(c.DataDir, "api-token"))
		if info.Mode().Perm() != 0600 {
			t.Fatal(info.Mode())
		}
	}
}
func TestHTTPMustBeLoopback(t *testing.T) {
	t.Setenv("TASKOS_HTTP_ADDR", "0.0.0.0:8080")
	if _, err := Load(); err == nil {
		t.Fatal("public bind accepted")
	}
}
