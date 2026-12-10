// Command pp serves the owner's planner on IPv4 loopback by default or on tailscale0 by opt-in.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/pp"
	"github.com/vinayprograms/karya/internal/pp/store"
)

func run(ctx context.Context, terminal io.Writer) error {
	cfg, err := config.Load()
	if err != nil {
		return errors.New("invalid Karya configuration")
	}
	l, origin, err := pp.Listen(cfg.PP)
	if err != nil {
		return err
	}
	defer l.Close()
	s, err := store.Open(cfg)
	if err != nil {
		return errors.New("cannot open configured projects directory")
	}
	defer s.Close()
	reader := pp.NewStoreReader(s, cfg)
	author := pp.NewAuthorBackend(s, cfg)
	app := pp.NewPlanner(reader, time.Now, pp.MountExport(reader, time.Now), func(mux *http.ServeMux) { pp.RegisterAuthorRoutes(mux, author) })
	srv := pp.Server(pp.Guard(origin, app))
	srv.BaseContext = func(net.Listener) context.Context { return ctx }
	if _, err = fmt.Fprintln(terminal, origin); err != nil {
		return err
	}
	defer startWatching(ctx, terminal, s.Watch)()
	stop := context.AfterFunc(ctx, func() { srv.Close() })
	defer stop()
	err = srv.Serve(l)
	return serveResult(err)
}
func startWatching(ctx context.Context, terminal io.Writer, watch func(context.Context) error) func() {
	watchCtx, stopWatch := context.WithCancel(ctx)
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		if watch(watchCtx) != nil {
			fmt.Fprintln(terminal, "Live change notifications unavailable; refresh manually.")
		}
	}()
	return func() { stopWatch(); <-watchDone }
}
func serveResult(err error) error {
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

var terminalPath = "/dev/tty"
var exit = os.Exit

func launch() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	tty, err := os.OpenFile(terminalPath, os.O_WRONLY, 0)
	if err != nil {
		return errors.New("pp requires a controlling terminal")
	}
	defer tty.Close()
	return run(ctx, tty)
}
func main() {
	if e := launch(); e != nil {
		fmt.Fprintln(os.Stderr, "pp:", e)
		exit(1)
	}
}
