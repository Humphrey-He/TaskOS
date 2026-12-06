package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"taskos/internal/config"
	"taskos/internal/doctor"
	"taskos/internal/domain"
)

type client struct {
	http        *http.Client
	base, token string
}

func (c client) request(method, path string, input any) ([]byte, error) {
	var body io.Reader
	if input != nil {
		b, e := json.Marshal(input)
		if e != nil {
			return nil, e
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1024*1024))
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", res.StatusCode, b)
	}
	return b, nil
}
func output(b []byte) error {
	var buf bytes.Buffer
	if err := json.Indent(&buf, b, "", "  "); err != nil {
		return err
	}
	fmt.Println(buf.String())
	return nil
}
func run(args []string) error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	global := flag.NewFlagSet("taskosctl", flag.ContinueOnError)
	data := global.String("data", c.DataDir, "development data directory")
	url := global.String("url", "", "explicit loopback HTTP endpoint instead of Unix Socket")
	if err = global.Parse(args); err != nil {
		return err
	}
	args = global.Args()
	if len(args) == 0 {
		return errors.New("usage: taskosctl [--data DIR] doctor|token|health|tasks|demo|create|get|approve|cancel|artifact")
	}
	c.DataDir = *data
	if args[0] == "doctor" {
		b, _ := json.Marshal(doctor.Inspect())
		return output(b)
	}
	token, err := c.Token(false)
	if err != nil {
		return fmt.Errorf("start taskosd first; API token is unavailable: %w", err)
	}
	if args[0] == "token" {
		fmt.Println(token)
		return nil
	}
	httpClient := &http.Client{Timeout: 15 * time.Second}
	base := "http://" + c.HTTPAddr
	if *url != "" {
		base = *url
	} else if runtime.GOOS == "linux" {
		httpClient.Transport = &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", c.Socket())
		}}
		base = "http://unix"
	}
	cl := client{httpClient, base, token}
	var b []byte
	switch args[0] {
	case "health":
		b, err = cl.request("GET", "/api/system", nil)
	case "tasks":
		b, err = cl.request("GET", "/api/tasks", nil)
	case "demo":
		b, err = cl.request("POST", "/api/tasks", domain.Input{Goal: "检查测试仓库并生成可追溯报告", Repository: filepath.Join(c.DataDir, "fixture"), Budget: 2})
	case "create":
		flags := flag.NewFlagSet("create", flag.ContinueOnError)
		goal := flags.String("goal", "", "repository report title")
		repo := flags.String("repo", "", "allowed repository root")
		budget := flags.Int("budget", 2, "maximum activity dispatches")
		if err = flags.Parse(args[1:]); err != nil {
			return err
		}
		b, err = cl.request("POST", "/api/tasks", domain.Input{Goal: *goal, Repository: *repo, Budget: *budget})
	case "get", "approve", "cancel", "artifact":
		if len(args) != 2 {
			return errors.New("command requires exactly one ID")
		}
		id := args[1]
		if len(id) > 128 {
			return errors.New("invalid ID")
		}
		for _, r := range id {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
				return errors.New("ID must be lowercase hexadecimal")
			}
		}
		switch args[0] {
		case "get":
			b, err = cl.request("GET", "/api/tasks/"+id, nil)
		case "artifact":
			b, err = cl.request("GET", "/api/artifacts/"+id, nil)
		case "cancel":
			b, err = cl.request("POST", "/api/tasks/"+id+"/cancel", struct{}{})
		case "approve":
			var raw []byte
			raw, err = cl.request("GET", "/api/tasks/"+id, nil)
			if err == nil {
				var d domain.Detail
				err = json.Unmarshal(raw, &d)
				if err == nil {
					b, err = cl.request("POST", "/api/tasks/"+id+"/approve", map[string]string{"intent_digest": d.Task.IntentDigest})
				}
			}
		}
	default:
		return errors.New("unknown command")
	}
	if err != nil {
		return err
	}
	return output(b)
}
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
