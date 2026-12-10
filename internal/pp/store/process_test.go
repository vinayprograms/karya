//go:build linux || darwin

package store

import (
	"bufio"
	"context"
	"fmt"
	"github.com/vinayprograms/karya/internal/config"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Each child resolves its own opaque IDs and reads the same base revision before the parent releases the start barrier.
func TestProcessWriter(t *testing.T) {
	root := os.Getenv("PP_PROCESS_TEST_ROOT")
	if root == "" {
		return
	}
	s := must(Open(&config.Config{Directories: config.Directories{Projects: root}}))
	defer s.Close()
	p := must(s.Projects())[0].ID
	f := must(s.Files(p))[0].ID
	d := must(s.Read(p, f))
	fmt.Println(d.Revision)
	var b [1]byte
	_, e := io.ReadFull(os.Stdin, b[:])
	ok(e)
	_, e = s.Replace(p, f, d.Revision, []byte("# writer "+string(b[:])))
	switch e {
	case nil:
		fmt.Println("saved")
	case ErrConflict:
		fmt.Println("conflict")
	default:
		t.Fatal(e)
	}
}
func TestSeparateProcessLock(t *testing.T) {
	s, p, r, _ := setup(t)
	base := must(s.CreateZettel(p, "base"))
	project := must(os.Open(filepath.Join(r, "alpha")))
	defer project.Close()
	guard := must(lock(project))
	defer guard.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	out := make(chan string, 2)
	var cmds []*exec.Cmd
	for i := range 2 {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProcessWriter$")
		cmd.Env = append(os.Environ(), "PP_PROCESS_TEST_ROOT="+r)
		cmd.Stderr = os.Stderr
		w := must(cmd.StdinPipe())
		rd := bufio.NewReader(must(cmd.StdoutPipe()))
		ok(cmd.Start())
		cmds = append(cmds, cmd)
		if v := must(rd.ReadString('\n')); v != base.Revision+"\n" {
			t.Fatal(v)
		}
		_, e := w.Write([]byte{byte('A' + i)})
		ok(e)
		ok(w.Close())
		go func() { v, _ := rd.ReadString('\n'); out <- v }()
	}
	select {
	case v := <-out:
		t.Fatal("a separate writer bypassed the advisory lock:", v)
	case <-time.After(150 * time.Millisecond):
	}
	ok(unix.Flock(fd(guard), unix.LOCK_UN))
	seen := map[string]int{}
	for range 2 {
		select {
		case v := <-out:
			seen[v]++
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	for _, c := range cmds {
		ok(c.Wait())
	}
	if seen["saved\n"] != 1 || seen["conflict\n"] != 1 {
		t.Fatal(seen)
	}
	f := must(s.Files(p))[0]
	if v := string(must(s.Read(p, f.ID)).Bytes); v != "# writer A" && v != "# writer B" {
		t.Fatal(v)
	}
}
