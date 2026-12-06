package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	DataDir        string
	AllowedRoots   []string
	HTTPAddr       string
	AllowedOrigins []string
}

func Load() (Config, error) {
	data := os.Getenv("TASKOS_DATA_DIR")
	if data == "" {
		data = ".taskos-dev"
	}
	abs, err := filepath.Abs(data)
	if err != nil {
		return Config{}, err
	}
	roots := filepath.SplitList(os.Getenv("TASKOS_ALLOWED_ROOTS"))
	if len(roots) == 0 {
		roots = []string{filepath.Join(abs, "fixture")}
	}
	addr := os.Getenv("TASKOS_HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return Config{}, err
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return Config{}, errors.New("TASKOS_HTTP_ADDR must use an explicit loopback IP")
	}
	origins := []string{}
	if name, domain := os.Getenv("CODESPACE_NAME"), os.Getenv("GITHUB_CODESPACES_PORT_FORWARDING_DOMAIN"); name != "" && domain != "" {
		_, port, _ := net.SplitHostPort(addr)
		origins = append(origins, "https://"+name+"-"+port+"."+domain)
	}
	return Config{abs, roots, addr, origins}, nil
}
func (c Config) Socket() string { return filepath.Join(c.DataDir, "runtime", "taskos.sock") }
func (c Config) Token(create bool) (string, error) {
	path := filepath.Join(c.DataDir, "api-token")
	if b, err := os.ReadFile(path); err == nil {
		value := strings.TrimSpace(string(b))
		if len(value) != 64 {
			return "", errors.New("invalid API token file")
		}
		if _, err = hex.DecodeString(value); err != nil {
			return "", errors.New("invalid API token encoding")
		}
		if err = os.Chmod(path, 0600); err != nil {
			return "", err
		}
		return value, nil
	} else if !errors.Is(err, os.ErrNotExist) || !create {
		return "", err
	}
	if err := os.MkdirAll(c.DataDir, 0700); err != nil {
		return "", err
	}
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b[:])
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(token + "\n")
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
	}
	return token, err
}
