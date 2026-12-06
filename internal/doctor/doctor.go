package doctor

import (
	"database/sql"
	_ "modernc.org/sqlite"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}
type Report struct {
	Mode                      string  `json:"mode"`
	Checks                    []Check `json:"checks"`
	ArbitraryExecutionEnabled bool    `json:"arbitrary_execution_enabled"`
}

func Inspect() Report {
	r := Report{Mode: "M0 built-in read-only repository inspection"}
	add := func(name, status, detail string) { r.Checks = append(r.Checks, Check{name, status, detail}) }
	if runtime.GOOS == "linux" {
		add("operating_system", "PASS", "Linux")
	} else {
		add("operating_system", "FAIL", "daemon requires Linux; portable unit tests can run here")
	}
	if p, e := exec.LookPath("git"); e == nil {
		add("git", "PASS", p)
	} else {
		add("git", "FAIL", "git is required")
	}
	if db, e := sql.Open("sqlite", ":memory:"); e == nil {
		var version string
		e = db.QueryRow("SELECT sqlite_version()").Scan(&version)
		if e == nil {
			_, e = db.Exec("CREATE VIRTUAL TABLE temp.fts_probe USING fts5(content)")
		}
		if e == nil {
			add("sqlite_fts5", "PASS", "embedded SQLite "+version+"; FTS5 creation succeeded")
		} else {
			add("sqlite_fts5", "FAIL", "embedded SQLite feature probe failed")
		}
		db.Close()
	} else {
		add("sqlite_fts5", "FAIL", "embedded SQLite unavailable")
	}
	if v, e := os.ReadFile("/proc/sys/kernel/osrelease"); e == nil {
		add("kernel", "INFO", strings.TrimSpace(string(v)))
	}
	if _, e := os.Stat("/sys/fs/cgroup/cgroup.controllers"); e == nil {
		add("cgroup_v2", "DETECTED", "presence only; controller delegation and enforcement are NOT verified")
	} else {
		add("cgroup_v2", "UNVERIFIED", "not detected")
	}
	namespaces := []string{}
	for _, name := range []string{"user", "mnt", "pid", "net"} {
		if _, e := os.Stat(filepath.Join("/proc/self/ns", name)); e == nil {
			namespaces = append(namespaces, name)
		}
	}
	add("namespaces", "INFO", strings.Join(namespaces, ",")+"; creation and isolation are NOT verified")
	add("landlock", "UNVERIFIED", "ABI and enforcement probe deferred to native sandbox implementation")
	add("seccomp", "UNVERIFIED", "filter installation and enforcement are NOT verified")
	add("sandbox_enforcement", "UNSUPPORTED", "arbitrary commands, patch application, plugins and untrusted-code execution are disabled")
	return r
}
