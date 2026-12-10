package task

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vinayprograms/karya/internal/jira"
)

const window = "2024-02-29..2024-03-02"

func TestDateWindowGrammar(t *testing.T) {
	for _, raw := range []string{window, "2025-12-31..2026-01-01", "2026-01-01..2026-01-01"} {
		s, err := ParseSchedule(raw)
		if err != nil {
			t.Fatal(err)
		}
		first, last := s.Bounds()
		if s.FormatToken() != raw || s.HasTime || s.HasEnd || !s.Contains(first) || !s.Contains(last) || s.Contains(last.AddDate(0, 0, 1)) {
			t.Fatal(raw, s)
		}
	}
	for _, raw := range []string{"..", "2025-01-01..", "..2025-01-01", "2024-02-29...2024-03-02", window + "..2024-04-01", "2024-02-30..2024-03-02", "2025-02-29..2025-03-01", "2024-03-01..2024-02-29", "2024-2-29..2024-03-02", "daily..daily", window + "!2d", window + "+1w", window + "T09:00", "2024-02-29.. 2024-03-02"} {
		if _, err := ParseSchedule(raw); err == nil {
			t.Error(raw)
		}
	}
}

func TestWindowFilter(t *testing.T) {
	tasks := []*Task{{ScheduledAt: window, DueAt: window}, {DueAt: "bad2024-03-01"}}
	for q, n := range map[string]int{"@2024-03-01": 1, "@s:2024-02-29": 1, "@d:2024-03-02": 1, "@s:2024-01-01..2024-02-29": 1, "@d:2024-03-02..2024-04-01": 1, "@s:2024-03-03..2024-03-04": 0, "@<2024-03-02": 0, "@<=2024-03-02": 1, "@>2024-02-29": 0, "@>=2024-02-29": 1, "@s:2024-02": 1, "@s:overdue": 1} {
		if got := FilterTasks(tasks, q); len(got) != n {
			t.Errorf("%s: %v", q, got)
		}
	}
	if n := len(FilterTasks(tasks[1:], "@2024-03-01")); n != 0 {
		t.Fatal("substring fallback", n)
	}
}

func TestWindowMutation(t *testing.T) {
	const before = "TODO: same\r\n  - TODO: [token] same user@s:invalid\t@2024-02-29..2024-03-02\t@d:old #tag ^ref >> me\r\n    LOG: keep\r\n"
	cfg := fixture(t, before)
	path := cfg.GetInboxFilePath()
	line := strings.Split(before, "\n")[1]
	item := ParseLine(cfg, line, "", "", path)
	item.LineNum = 1
	check := func(want string) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Fatalf("got %q, want %q: %v", data, want, err)
		}
	}
	if item.ScheduledAt != window || item.DueAt != "old" {
		t.Fatal(item)
	}
	if err := SetTaskDate(item, "2024-03-02", window+"!1d", false, false); err == nil {
		t.Fatal("accepted decorated range")
	}
	check(before)
	if err := SetTaskDate(item, "2024-03-02", window, false, false); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(strings.Replace(before, "@"+window, "@s:2024-03-02", 1), "@d:old", "@d:"+window, 1)
	check(want)
	if item.ScheduledAt != "2024-03-02" || item.DueAt != window || item.LineNum != 2 {
		t.Fatal(item)
	}
	if err := SetTaskDate(item, "", "", true, true); err != nil {
		t.Fatal(err)
	}
	want = strings.Replace(want, "\t@s:2024-03-02\t@d:"+window, "", 1)
	check(want)
	for _, line := range []string{"TODO: x @s:one @s:two", "TODO: x @one @s:two", "TODO: x @one @two"} {
		if _, err := applyDateChanges(line, window, "", false, false); err == nil {
			t.Fatal(line)
		}
	}
	item = ParseLine(cfg, "TODO: x @one @s:two @d:first @d:second @word..word", "", "", path)
	if item.ScheduledAt != "two" || item.DueAt != "first" || !strings.Contains(item.Title, "@word..word") {
		t.Fatal(item)
	}
}

func TestWindowAgenda(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	saved := time.Local
	time.Local = zone
	defer func() { time.Local = saved }()
	day := func(d int) time.Time { return time.Date(2026, 3, d, 0, 0, 0, 0, zone) }
	cfg := fixture(t, "")
	cfg.Todo.Someday = []string{"LATER"}
	cfg.Todo.InProgress = []string{"DOING"}
	cfg.Schedule.DefaultWarningDays = 2
	const raw = "2026-03-07..2026-03-09"
	for _, kw := range []string{"TODO", "DONE", "MEETING", "LATER", "DOING"} {
		for _, over := range []bool{false, true} {
			items := map[time.Time][]AgendaItem{}
			item := &Task{Keyword: kw}
			for _, due := range []bool{false, true} {
				addAgendaEntries(cfg, item, raw, due, day(7), day(10), day(10), over, items)
			}
			for i := 7; i <= 9; i++ {
				rows := items[day(i)]
				if len(rows) != 2 || rows[0].HasTime || rows[0].Schedule.FormatToken() != raw || rows[0].IsCompleted != (kw == "DONE") || rows[1].DueWindow != (i < 9) || rows[1].IsDeadline != (i == 9) {
					t.Fatal(i, rows)
				}
			}
			if (len(items[day(10)]) == 2) != (over && (kw == "TODO" || kw == "DOING")) {
				t.Fatal(kw, over, items)
			}
		}
	}
	for _, today := range []int{5, 7, 8, 9, 10} {
		items := map[time.Time][]AgendaItem{}
		addAgendaEntries(cfg, &Task{Keyword: "TODO"}, raw, true, day(8), day(8), day(today), true, items)
		if len(items) != 1 || len(items[day(8)]) != 1 || items[day(8)][0].Warning != (today >= 7 && today < 9) {
			t.Fatal(today, items)
		}
	}
}

func TestWindowPicker(t *testing.T) {
	p := NewDatePicker(&Task{ScheduledAt: window, DueAt: "2025-01-01"}, FieldScheduled)
	if !strings.Contains(p.View(100), "end day") {
		t.Fatal("missing end-day help")
	}
	p.Update("f")
	p.Update("f")
	s, _, _, _ := p.Result()
	if s != window {
		t.Fatal(s)
	}
	p.Update("<")
	p.Update(">")
	p.Update(">")
	p.HasTime = true
	p.Update("enter")
	if p.Confirmed || p.ErrorMsg == "" {
		t.Fatal("accepted incompatible time")
	}
	p.HasTime = false
	p.Update("enter")
	s, _, _, _ = p.Result()
	if !p.Confirmed || s != "2024-02-29..2024-03-03" {
		t.Fatal(s)
	}
	p.Update("e")
	s, _, _, _ = p.Result()
	if s != "2024-02-29" {
		t.Fatal(s)
	}
	p.Update("e")
	s, _, _, _ = p.Result()
	if s != "2024-02-29..2024-02-29" {
		t.Fatal(s)
	}
	p.Update("backspace")
	p.Confirmed = false
	p.HasWarning = true
	p.Update("enter")
	if !p.Confirmed {
		t.Fatal("clearing must ignore incompatible controls")
	}
	_, _, remove, _ := p.Result()
	if !remove {
		t.Fatal("not cleared")
	}
	p.Update("esc")
	if !p.Cancelled {
		t.Fatal("not cancelled")
	}
}

func TestWindowJiraAndMCP(t *testing.T) {
	cfg := fixture(t, "TODO: [ABC-1] release @s:"+window+"\n  - https://jira/browse/ABC-1\n")
	server := MCPServer{config: cfg}
	_, res, err := server.scheduleTask(t.Context(), nil, ScheduleTaskArgs{Keyword: "TODO", Title: "release", DueAt: window})
	if err != nil || !res.Success {
		t.Fatal(err, res)
	}
	tasks, err := ListTasks(cfg, "", true)
	if err != nil || len(tasks) != 1 {
		t.Fatal(err, tasks)
	}
	item := tasks[0]
	_, list, err := server.listTasks(t.Context(), nil, ListTasksArgs{})
	if err != nil || len(list.Tasks) != 1 {
		t.Fatal(err, list)
	}
	info := list.Tasks[0]
	if info.ScheduledAt != window || info.DueAt != window {
		t.Fatal(info)
	}
	before, _ := os.ReadFile(item.FilePath)
	for _, d := range []string{"2024-03-02", "2024-03-03"} {
		issue := jira.Issue{Key: "ABC-1", Fields: jira.IssueFields{DueDate: d}}
		err := updateExistingTask(cfg, item, &issue, nil, "https://jira")
		if (err != nil) != (d == "2024-03-03") {
			t.Fatal(err)
		}
		after, _ := os.ReadFile(item.FilePath)
		if string(after) != string(before) {
			t.Fatal(string(after))
		}
	}
}

func TestRangeBesideRepeater(t *testing.T) {
	cfg := fixture(t, "TODO: work @s:"+window+" @d:2024-03-01+1w\nMEETING: event @s:"+window+" @d:2024-03-01+1w\n")
	tasks, err := ListTasks(cfg, "", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range tasks {
		if item.Keyword == "TODO" {
			ok, err := CompleteRecurringTask(item, cfg, "DONE")
			if err != nil || !ok || item.DueAt != "2024-03-08+1w" || item.ScheduledAt != window {
				t.Fatal(ok, err, item)
			}
		}
	}
	now := time.Date(2024, 3, 8, 12, 0, 0, 0, time.Local)
	for range 2 {
		if err := Refresh(cfg, now); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(cfg.GetInboxFilePath())
	if strings.Count(string(data), "@s:"+window+" @d:2024-03-08+1w") != 2 {
		t.Fatal(string(data))
	}
}

func TestWindowReportIntegration(t *testing.T) {
	cfg := fixture(t, "TODO: timed work @s:"+window+" @d:2024-03-08+1w\n  * CLOCK: 2024-03-01T09:00--2024-03-01T10:00\n  * LOG(TODO -> DONE): 2024-03-01T10:00\nDONE: finished @d:"+window+"\nTODO: point @d:2024-03-01\n")
	day, _ := time.ParseInLocation(time.DateOnly, "2024-03-01", time.Local)
	report, err := QueryClockTable(cfg, day, day)
	if err != nil || len(report.Projects) != 1 || !report.Projects[0].Entries[0].WasCompleted {
		t.Fatal(err, report)
	}
	server := NewMCPServer(cfg)
	q := AgendaQuery{Start: "2024-03-01", End: "2024-03-01", IncludeOverdue: true}
	_, result, err := server.agenda(t.Context(), nil, q)
	if err != nil || len(result.Items) != 1 || result.Items[0].Day != q.Start || result.Items[0].SourceToken != window {
		t.Fatal(err, result)
	}
	q.IncludeCompleted = true
	_, result, err = server.agenda(t.Context(), nil, q)
	if err != nil || len(result.Items) != 3 {
		t.Fatal(err, result)
	}
	cfg.Directories.Projects += "/missing"
	if _, _, err := server.agenda(t.Context(), nil, q); err == nil {
		t.Fatal("missing project directory")
	}
	q.End = "invalid"
	if _, _, err := server.agenda(t.Context(), nil, q); err == nil {
		t.Fatal("invalid query")
	}
}

func TestJiraPointUpdateAndAmbiguity(t *testing.T) {
	for _, token := range []string{"", " @d:2025-01-01 @d:other"} {
		cfg := fixture(t, "TODO: [ABC-1] issue"+token+"\n")
		tasks, err := ListTasks(cfg, "", true)
		if err != nil {
			t.Fatal(err)
		}
		err = updateExistingTask(cfg, tasks[0], &jira.Issue{Key: "ABC-1", Fields: jira.IssueFields{DueDate: "2025-01-02"}}, nil, "https://jira")
		if (err != nil) != (token != "") {
			t.Fatal(err)
		}
	}
	line, err := EditDateTokens("TODO: unchanged", "", window, false, false)
	if err != nil || line != "TODO: unchanged @d:"+window {
		t.Fatal(err, line)
	}
}

func TestAdvanceTargetsExactDateField(t *testing.T) {
	for _, tc := range []struct {
		line string
		ok   bool
	}{{"TODO: mail user@s:2024-03-01+1w @s:2024-03-01+1w", true}, {"TODO: duplicates @s:2024-03-01+1w @s:2024-03-01+1w", false}, {"TODO: changed @s:2024-03-01+1w!3d", false}} {
		cfg := fixture(t, tc.line+"\n")
		item := ParseLine(cfg, tc.line, "", "", cfg.GetInboxFilePath())
		item.LineNum = 1
		err := advanceDateInFile(item, "2024-03-01+1w", "2024-03-08+1w", true)
		if (err == nil) != tc.ok {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(item.FilePath)
		want := tc.line
		if tc.ok {
			want = strings.TrimSuffix(want, "2024-03-01+1w") + "2024-03-08+1w"
		}
		if string(data) != want+"\n" || item.RawTitle != strings.TrimPrefix(want, "TODO: ") {
			t.Fatal(item, string(data))
		}
	}
}
