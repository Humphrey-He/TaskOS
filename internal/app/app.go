package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"taskos/internal/api"
	"taskos/internal/config"
	"taskos/internal/domain"
	"taskos/internal/engine"
	"taskos/internal/executor"
	"taskos/internal/platform"
	"taskos/internal/policy"
	"taskos/internal/store"
)

type privateListener struct{ net.Listener }

func (l privateListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if platform.PeerAllowed(conn) {
			return conn, nil
		}
		conn.Close()
	}
}
func Run(parent context.Context, c config.Config, logger *log.Logger) error {
	if err := os.MkdirAll(c.DataDir, 0700); err != nil {
		return err
	}
	if err := os.Chmod(c.DataDir, 0700); err != nil {
		return err
	}
	unlock, err := platform.Lock(filepath.Join(c.DataDir, "daemon.lock"))
	if err != nil {
		return err
	}
	defer unlock()
	token, err := c.Token(true)
	if err != nil {
		return err
	}
	db, err := store.Open(filepath.Join(c.DataDir, "taskos.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	if err = db.Recover(); err != nil {
		return err
	}
	p := policy.Policy{Roots: c.AllowedRoots}
	ex, err := executor.New(p, filepath.Join(c.DataDir, "executor-home"))
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(c.Socket()), 0700); err != nil {
		return err
	}
	if info, e := os.Lstat(c.Socket()); e == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return errors.New("refusing to remove a non-socket runtime path")
		}
		if err = os.Remove(c.Socket()); err != nil {
			return err
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	unix, err := net.Listen("unix", c.Socket())
	if err != nil {
		return err
	}
	defer unix.Close()
	defer os.Remove(c.Socket())
	if err = os.Chmod(c.Socket(), 0600); err != nil {
		return err
	}
	tcp, err := net.Listen("tcp", c.HTTPAddr)
	if err != nil {
		return err
	}
	defer tcp.Close()
	handler := (&api.Server{Store: db, Policy: p, Config: c, Token: token}).Handler()
	newServer := func() *http.Server {
		return &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 * 1024}
	}
	webServer, socketServer := newServer(), newServer()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	errs := make(chan error, 2)
	go func() { errs <- webServer.Serve(tcp) }()
	go func() { errs <- socketServer.Serve(privateListener{unix}) }()
	workerDone := make(chan struct{})
	e := engine.Engine{Store: db, Executor: ex, DataDir: c.DataDir}
	go func() {
		defer close(workerDone)
		e.Run(ctx, func(err error) { logger.Printf("worker event code=%s", domain.Code(err)) })
	}()
	logger.Printf("TaskOS M0 ready on http://%s; private development access; arbitrary execution disabled", c.HTTPAddr)
	var serveErr error
	select {
	case <-parent.Done():
	case serveErr = <-errs:
	}
	cancel()
	shutdown, stop := context.WithTimeout(context.Background(), 7*time.Second)
	defer stop()
	_ = webServer.Shutdown(shutdown)
	_ = socketServer.Shutdown(shutdown)
	select {
	case <-workerDone:
	case <-shutdown.Done():
		return fmt.Errorf("worker shutdown timed out; persisted steps will require recovery")
	}
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return serveErr
	}
	return nil
}
