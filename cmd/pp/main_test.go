package main

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLaunchFailure(t *testing.T) {
	old, oldExit := terminalPath, exit
	defer func() { terminalPath = old; exit = oldExit }()
	terminalPath = filepath.Join(t.TempDir(), "missing")
	called := false
	exit = func(code int) { called = code == 1 }
	main()
	if !called {
		t.Fatal("command succeeded without terminal")
	}
	terminalPath = os.DevNull
	t.Setenv("PROJECTS", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("HOME", t.TempDir())
	if launch() == nil {
		t.Fatal("missing projects accepted")
	}
}
func TestStart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PROJECTS", t.TempDir())
	dir := filepath.Join(home, ".config", "karya")
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{"[invalid", "[pp]\nport=-1"} {
		if e := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
		if run(context.Background(), io.Discard) == nil {
			t.Fatal("invalid config accepted")
		}
	}
	if e := os.Remove(filepath.Join(dir, "config.toml")); e != nil {
		t.Fatal(e)
	}
	pr, pw := io.Pipe()
	pr.Close()
	if run(context.Background(), pw) == nil {
		t.Fatal("accepted closed terminal")
	}
	if serveResult(io.EOF) != io.EOF {
		t.Fatal("missing serve failure")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r, w := io.Pipe()
	defer r.Close()
	done := make(chan error, 1)
	go func() { defer w.Close(); done <- run(ctx, w) }()
	origin, e := bufio.NewReader(r).ReadString('\n')
	if e != nil {
		t.Fatal(e)
	}
	client := http.Client{Timeout: time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	res, e := client.Get(strings.TrimSpace(origin))
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal(res.Status)
	}
	cancel()
	if e := <-done; e != nil {
		t.Fatal(e)
	}
}
