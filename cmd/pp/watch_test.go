package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

func TestWatcherUnavailableAllowsManualRefresh(t *testing.T) {
	var terminal bytes.Buffer
	stop := startWatching(context.Background(), &terminal, func(context.Context) error { return errors.New("sensitive path") })
	stop()
	if !strings.Contains(terminal.String(), "refresh manually") || strings.Contains(terminal.String(), "sensitive path") {
		t.Fatal(terminal.String())
	}
}
