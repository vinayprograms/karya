package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vinayprograms/karya/internal/config"
)

func TestWindowHTTPRoundTrip(t *testing.T) {
	old, loc := cfg, time.Local
	t.Cleanup(func() { cfg, time.Local = old, loc })
	time.Local = time.FixedZone("west", -8*3600)
	cfg = &config.Config{Directories: config.Directories{Karya: t.TempDir(), Projects: t.TempDir()}, Todo: config.Todo{Active: []string{"TODO"}}}
	const window = "2026-02-26..2026-03-02"
	before := "TODO: [p] release @s:" + window + "\n  TODO: [c] child @d:" + window + "\n"
	if err := os.WriteFile(cfg.GetInboxFilePath(), []byte(before), 0600); err != nil {
		t.Fatal(err)
	}
	res := httptest.NewRecorder()
	handleTasks(res, httptest.NewRequest("GET", "/api/tasks", nil))
	var roots []taskJSON
	if err := json.Unmarshal(res.Body.Bytes(), &roots); err != nil || len(roots) != 1 || len(roots[0].Children) != 1 {
		t.Fatal(err, res.Body.String())
	}
	root, child := roots[0], roots[0].Children[0]
	if root.Date != "2026-02-26" || child.DueDate != root.Date || root.ScheduledAt != window || child.DueAt != window {
		t.Fatal(roots)
	}
	patch := httptest.NewRequest("PATCH", "/", strings.NewReader(`{"dueAt":"`+child.DueAt+`"}`))
	patch.SetPathValue("id", "c")
	res = httptest.NewRecorder()
	handleTaskScheduleUpdate(res, patch)
	if res.Code != 200 {
		t.Fatal(res.Body.String())
	}
	res = httptest.NewRecorder()
	handleAgenda(res, httptest.NewRequest("GET", "/api/agenda?start=2026-03-02&end=2026-03-02", nil))
	var rows []agendaItemJSON
	if err := json.Unmarshal(res.Body.Bytes(), &rows); err != nil || len(rows) != 2 {
		t.Fatal(err, res.Body.String())
	}
	for _, row := range rows {
		field := "scheduled"
		if row.ID == "c" {
			field = "due"
		}
		if row.SourceToken != window || row.DateField != field || row.Date != "2026-03-02" || row.Start != "" {
			t.Fatal(row)
		}
	}
	after, _ := os.ReadFile(cfg.GetInboxFilePath())
	if string(after) != before {
		t.Fatal(string(after))
	}
}
