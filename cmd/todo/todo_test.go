package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/editor"
	"github.com/vinayprograms/karya/internal/task"
)

func createTestConfig() *config.Config {
	return &config.Config{
		Todo: config.Todo{
			Active:     []string{"TODO", "TASK"},
			InProgress: []string{"DOING", "WIP"},
			Completed:  []string{"DONE", "COMPLETED"},
			Someday:    []string{"SOMEDAY", "MAYBE"},
			Events:     []string{"REMINDER", "MEETING"},
		},
	}
}

func TestTask_IsActive(t *testing.T) {
	cfg := createTestConfig()
	tests := []struct {
		keyword string
		want    bool
	}{
		{"TODO", true},
		{"DONE", false},
		{"SOMEDAY", false},
		{"INVALID", false},
	}
	for _, tt := range tests {
		tk := task.ParseLine(cfg, tt.keyword+": test", "proj", "zettel", "test.md")
		if tk == nil {
			if tt.want {
				t.Errorf("Task.IsActive() = nil, want %v", tt.want)
			}
			continue
		}
		if got := tk.IsActive(cfg); got != tt.want {
			t.Errorf("Task.IsActive() = %v, want %v", got, tt.want)
		}
	}
}

func TestTask_IsCompleted(t *testing.T) {
	cfg := createTestConfig()
	tests := []struct {
		keyword string
		want    bool
	}{
		{"DONE", true},
		{"TODO", false},
		{"SOMEDAY", false},
		{"INVALID", false},
	}
	for _, tt := range tests {
		tk := task.ParseLine(cfg, tt.keyword+": test", "proj", "zettel", "test.md")
		if tk == nil {
			if tt.want {
				t.Errorf("Task.IsCompleted() = nil, want %v", tt.want)
			}
			continue
		}
		if got := tk.IsCompleted(cfg); got != tt.want {
			t.Errorf("Task.IsCompleted() = %v, want %v", got, tt.want)
		}
	}
}

func TestTask_IsSomeday(t *testing.T) {
	cfg := createTestConfig()
	tests := []struct {
		keyword string
		want    bool
	}{
		{"SOMEDAY", true},
		{"MAYBE", true},
		{"TODO", false},
		{"DONE", false},
		{"INVALID", false},
	}
	for _, tt := range tests {
		tk := task.ParseLine(cfg, tt.keyword+": test", "proj", "zettel", "test.md")
		if tk == nil {
			if tt.want {
				t.Errorf("Task.IsSomeday() = nil, want %v", tt.want)
			}
			continue
		}
		if got := tk.IsSomeday(cfg); got != tt.want {
			t.Errorf("Task.IsSomeday() = %v, want %v", got, tt.want)
		}
	}
}

func TestParseLine(t *testing.T) {
	cfg := createTestConfig()
	tests := []struct {
		line    string
		project string
		zettel  string
		want    *task.Task
	}{
		{
			line:    "TODO: Write documentation #urgent @2023-10-01 >> john",
			project: "proj1",
			zettel:  "20231001120000",
			want: &task.Task{
				Keyword:     "TODO",
				Title:       "Write documentation",
				Tags:        []string{"urgent"},
				ScheduledAt: "2023-10-01",
				Assignee:    "john",
				Project:     "proj1",
				Zettel:      "20231001120000",
			},
		},
		{
			line:    "DONE: Task completed",
			project: "proj2",
			zettel:  "20231001130000",
			want: &task.Task{
				Keyword: "DONE",
				Title:   "Task completed",
				Project: "proj2",
				Zettel:  "20231001130000",
			},
		},
		{
			line:    "INVALID: This should not parse",
			project: "proj3",
			zettel:  "zettel",
			want:    nil,
		},
		{
			line:    "TODO: Task without extras",
			project: "proj4",
			zettel:  "z",
			want: &task.Task{
				Keyword: "TODO",
				Title:   "Task without extras",
				Project: "proj4",
				Zettel:  "z",
			},
		},
		{
			line:    "SOMEDAY: Learn Go deeply #learning @2024-06-01",
			project: "personal",
			zettel:  "20240201000000",
			want: &task.Task{
				Keyword:     "SOMEDAY",
				Title:       "Learn Go deeply",
				Tags:        []string{"learning"},
				ScheduledAt: "2024-06-01",
				Project:     "personal",
				Zettel:      "20240201000000",
			},
		},
	}
	for _, tt := range tests {
		got := task.ParseLine(cfg, tt.line, tt.project, tt.zettel, "test.md")
		if (got == nil && tt.want != nil) || (got != nil && tt.want == nil) {
			t.Errorf("ParseLine(%q, %q, %q, %q) = %v, want %v", tt.line, tt.project, tt.zettel, "test.md", got, tt.want)
			continue
		}
		if got != nil && tt.want != nil {
			if got.Keyword != tt.want.Keyword || got.Title != tt.want.Title || strings.Join(got.Tags, ",") != strings.Join(tt.want.Tags, ",") || got.ScheduledAt != tt.want.ScheduledAt || got.Assignee != tt.want.Assignee || got.Project != tt.want.Project || got.Zettel != tt.want.Zettel {
				t.Errorf("ParseLine(%q, %q, %q, %q) = %v, want %v", tt.line, tt.project, tt.zettel, "test.md", got, tt.want)
			}
		}
	}
}

func TestProcessFile(t *testing.T) {
	cfg := createTestConfig()

	// Create temp directory structure
	tmpDir := t.TempDir()
	projectDir := filepath.Join(tmpDir, "testproject", "notes", "20240101000000")
	err := os.MkdirAll(projectDir, 0755)
	if err != nil {
		t.Fatal(err)
	}

	// Set the projects directory in config
	cfg.Directories.Projects = tmpDir
	cfg.Todo.Structured = true

	content := `TODO: Write code #urgent @2023-10-01 >> john
DONE: Completed task
SOMEDAY: Learn new language
INVALID: Skip this`

	filePath := filepath.Join(projectDir, "README.md")
	err = os.WriteFile(filePath, []byte(content), 0644)
	if err != nil {
		t.Fatal(err)
	}

	tasks, err := task.ProcessFile(cfg, filePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 3 {
		t.Errorf("Expected 3 tasks, got %d", len(tasks))
	}

	expectedKeywords := []string{"TODO", "DONE", "SOMEDAY"}
	for i, expectedKeyword := range expectedKeywords {
		if i >= len(tasks) || tasks[i].Keyword != expectedKeyword {
			t.Errorf("Expected task %d to have keyword %s, got %v", i, expectedKeyword, tasks[i])
		}
	}
}

func TestListTasks(t *testing.T) {
	cfg := createTestConfig()
	// Create empty temp directory
	tmpDir := t.TempDir()
	cfg.Directories.Projects = tmpDir
	cfg.Todo.Structured = true

	tasks, err := task.ListTasks(cfg, "", true)
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}
	if len(tasks) != 0 {
		t.Errorf("Expected 0 tasks, got %d", len(tasks))
	}
}

func TestRelationshipPickerListsLinksAndJumps(t *testing.T) {
	cfg := createTestConfig()
	current := &task.Task{ID: "test", Title: "Run tests", FilePath: "/tmp/tasks.md", LineNum: 1, References: []string{"build"}}
	prerequisite := &task.Task{ID: "build", Title: "Build project", FilePath: "/tmp/tasks.md", LineNum: 2, Project: "demo"}
	dependent := &task.Task{ID: "deploy", Title: "Deploy project", FilePath: "/tmp/tasks.md", LineNum: 3, References: []string{"test"}, InCycle: true}
	items := []list.Item{
		taskItem{task: current},
		taskItem{task: prerequisite},
		taskItem{task: dependent},
	}
	l := list.New(items, list.NewDefaultDelegate(), 80, 24)
	l.Select(0)
	m := model{config: cfg, list: l, tasks: []*task.Task{current, prerequisite, dependent}, allItems: items, customFilter: "hidden", termWidth: 80, termHeight: 24}

	m.relationshipTask = current
	m.relationshipTasks = []*task.Task{current, prerequisite, dependent}
	m.refreshRelationshipPicker()
	if !m.showingRelationships {
		t.Fatal("relationship picker did not open")
	}
	if got, want := len(m.relationshipPicker.Items()), 4; got != want {
		t.Fatalf("picker item count = %d, want %d", got, want)
	}
	if got := m.relationshipPicker.Items()[1].(relationshipItem).target; got != prerequisite {
		t.Fatalf("prerequisite target = %v, want %v", got, prerequisite)
	}
	if got := m.relationshipPicker.Items()[3].(relationshipItem).target; got != dependent {
		t.Fatalf("dependent target = %v, want %v", got, dependent)
	}
	if got := m.relationshipPicker.Items()[3].(relationshipItem).Title(); !strings.Contains(got, "⟲") {
		t.Fatalf("cycle indicator missing from picker item %q", got)
	}

	if selected, ok := m.list.SelectedItem().(taskItem); !ok || selected.task.ID != current.ID {
		t.Fatal("opening the link picker changed the main list selection")
	}
}

func TestCaretOpensRelationshipPickerAndEnterJumps(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "tasks.md")
	if err := os.WriteFile(filePath, []byte("TODO: [source] Source ^target\nTODO: [target] Target\n"), 0600); err != nil {
		t.Fatal(err)
	}
	current := &task.Task{Keyword: "TODO", ID: "source", Title: "Source", FilePath: filePath, LineNum: 1, References: []string{"target"}}
	target := &task.Task{Keyword: "TODO", ID: "target", Title: "Target", FilePath: filePath, LineNum: 2}
	items := []list.Item{taskItem{task: current}, taskItem{task: target}}
	l := list.New(items, list.NewDefaultDelegate(), 80, 24)
	m := model{list: l, tasks: []*task.Task{current, target}, allItems: items, config: createTestConfig(), customFilter: "source", termWidth: 80, termHeight: 24}

	cmd := m.openRelationshipPicker(current)
	if cmd == nil {
		t.Fatal("opening relationship picker did not request a task reload")
	}
	m.relationshipTasks = []*task.Task{current, target}
	m.tasks = []*task.Task{current, target}
	m.refreshRelationshipPicker()
	if !m.showingRelationships {
		t.Fatal("relationship picker did not open")
	}
	m.relationshipPicker.Select(1)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(model)
	if m.showingRelationships {
		t.Fatal("Enter did not close the relationship picker")
	}
	if cmd == nil {
		t.Fatal("Enter did not open the linked task's source file")
	}
	if m.list.Items()[0].(taskItem).task.ID != current.ID || m.list.Items()[1].(taskItem).task.ID != target.ID {
		t.Fatal("jumping to a linked task replaced the main list contents")
	}
	if m.customFilter != "source" {
		t.Fatalf("filter = %q, want it preserved", m.customFilter)
	}
	selected, ok := m.list.SelectedItem().(taskItem)
	if !ok || selected.task.ID != current.ID {
		t.Fatalf("selected item = %#v, want original task %q", m.list.SelectedItem(), current.ID)
	}
}

func TestRelationshipLookupIncludesCompletedTargets(t *testing.T) {
	cfg := createTestConfig()
	projectDir := t.TempDir()
	cfg.Directories.Projects = projectDir
	cfg.Todo.Structured = false
	if err := os.WriteFile(filepath.Join(projectDir, "tasks.md"), []byte("TODO: [active] Active task ^done\nDONE: [done] Completed prerequisite\n"), 0644); err != nil {
		t.Fatal(err)
	}

	tasks, err := relationshipLookupTasks(cfg)
	if err != nil {
		t.Fatal(err)
	}
	current := task.GetTaskByID(tasks, "active")
	if current == nil {
		t.Fatal("active task was not loaded")
	}
	dependencies := task.GetDependencies(tasks, current)
	if len(dependencies) != 1 || dependencies[0].ID != "done" {
		t.Fatalf("dependencies = %#v, want completed task [done]", dependencies)
	}
}

func TestRelationshipPickerShowsMissingReferences(t *testing.T) {
	current := &task.Task{ID: "source", Title: "Source task", References: []string{"missing"}}
	m := model{tasks: []*task.Task{current}, termWidth: 80, termHeight: 24}

	m.relationshipTask = current
	m.relationshipTasks = []*task.Task{current}
	m.refreshRelationshipPicker()
	item, ok := m.relationshipPicker.Items()[1].(relationshipItem)
	if !ok || item.target != nil || item.id != "missing" {
		t.Fatalf("missing reference item = %#v, want missing ID entry", m.relationshipPicker.Items()[1])
	}
	if got := item.Description(); !strings.Contains(got, "Not found") {
		t.Fatalf("missing reference description = %q", got)
	}
}

func TestResolveEditorLine(t *testing.T) {
	cfg := createTestConfig()
	for _, test := range []struct {
		name    string
		content string
		want    int
	}{
		{"cached duplicate", "TODO: [selected] Task #tag\nTODO: [selected] Task #tag\n", 2},
		{"shifted task", "TODO: Task\nUnrelated\n  * TODO: [selected] Task #tag\n", 3},
		{"changed keyword and title", "Unrelated\nTODO: mentions [selected]\nDOING: [selected] Renamed\n", 3},
		{"removed task", "TODO: Another task\n", 0},
		{"ambiguous moved task", "TODO: [selected] Task #tag\nUnrelated\nTODO: [selected] Task #tag\n", 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tasks.md")
			if err := os.WriteFile(path, []byte(test.content), 0600); err != nil {
				t.Fatal(err)
			}
			selected := task.ParseLine(cfg, "TODO: [selected] Task #tag", "demo", "", path)
			selected.LineNum = 2
			got, err := resolveEditorLine(cfg, path, selected)
			if got != test.want || (err != nil) != (test.want == 0) {
				t.Fatalf("resolved line = %d, error = %v; want line %d", got, err, test.want)
			}
		})
	}
}

func TestEditorOpensSelectedFulltextMatch(t *testing.T) {
	cfg := createTestConfig()
	cfg.Directories.Projects = t.TempDir()
	path := filepath.Join(cfg.Directories.Projects, "tasks.md")
	if err := os.WriteFile(path, []byte("Same GRC-591\n\nSame GRC-591\n"), 0600); err != nil {
		t.Fatal(err)
	}
	m := model{config: cfg, customFilter: "*grc-591", list: list.New(nil, list.NewDefaultDelegate(), 80, 24), termWidth: 80, termHeight: 24}
	m.applyCustomFilter()
	if len(m.list.Items()) != 2 {
		t.Fatalf("expected two search results, got %d", len(m.list.Items()))
	}
	m.list.Select(1)
	selected := m.list.SelectedItem().(taskItem).task
	line, err := resolveEditorLine(cfg, taskSourcePath(cfg, selected), selected)
	if err != nil || line != 3 {
		t.Fatalf("selected search result resolved to %d, %v; want line 3", line, err)
	}
}

func TestVimFamilyEditorKeepsRequestedLine(t *testing.T) {
	for _, name := range []string{"vim", "nvim", "nnvim"} {
		t.Run(name, func(t *testing.T) {
			startupMode := "--headless"
			if name == "vim" {
				startupMode = "-es"
			}
			path := filepath.Join(t.TempDir(), "task list.md")
			command := editor.Command(name, path, editor.At{Line: 2})
			if len(command.Args) != 4 || command.Args[1] != "-c" || command.Args[3] != path {
				t.Fatalf("editor did not receive a line jump: %q", command.Args)
			}
			if _, err := exec.LookPath(name); err != nil {
				t.Skipf("%s is not installed", name)
			}
			if err := os.WriteFile(path, []byte("first\nsecond\nthird\nfourth\n"), 0600); err != nil {
				t.Fatal(err)
			}
			args := []string{startupMode, "-u", "NONE", "-i", "NONE", "--cmd", "autocmd VimEnter * call cursor(4, 1)"}
			args = append(args, command.Args[1:3]...)
			args = append(args, "-c", "autocmd VimEnter * if line('.') != 2 | cquit | endif | qall!", path)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if output, err := exec.CommandContext(ctx, name, args...).CombinedOutput(); err != nil {
				t.Fatalf("cursor did not land on the selected line: %v\n%s", err, output)
			}
		})
	}
}

func TestTaskListTitleFollowsStructuredMode(t *testing.T) {
	cfg := createTestConfig()
	l := list.New(nil, list.NewDefaultDelegate(), 80, 24)
	l.SetShowTitle(false)
	m := model{config: cfg, list: l}

	checkTitle := func(want string) {
		t.Helper()
		title, _, _ := strings.Cut(m.View(), "\n")
		if got := strings.TrimSpace(ansi.Strip(title)); got != want {
			t.Errorf("task list title = %q, want %q", got, want)
		}
	}

	checkTitle("Tasks (All)")
	for _, step := range []struct {
		key        rune
		structured bool
		title      string
	}{
		{'s', true, "Tasks (Zettelkasten)"},
		{'u', false, "Tasks (All)"},
	} {
		updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{step.key}})
		m = updated.(model)
		if cmd == nil || cfg.Todo.Structured != step.structured {
			t.Fatalf("%c did not switch mode and request a reload", step.key)
		}
		checkTitle(step.title)
	}
}

func TestGroupAndFilterCompletedSubtasks(t *testing.T) {
	cfg := createTestConfig()
	cfg.Directories.Projects = t.TempDir()
	filePath := filepath.Join(cfg.Directories.Projects, "tasks.md")
	content := "TODO: Parent\n  DONE: Finished child\n  TODO: Open child\n    COMPLETED: Finished grandchild\n    TODO: Open grandchild\n"
	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name          string
		showCompleted bool
		want          string
	}{
		{"hidden", false, "Parent, Open child, Open grandchild"},
		{"shown", true, "Parent, Finished child, Open child, Finished grandchild, Open grandchild"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg.Todo.ShowCompleted = test.showCompleted
			tasks, err := task.ListTasks(cfg, "", cfg.Todo.ShowCompleted)
			if err != nil {
				t.Fatal(err)
			}
			grouped := groupAndFilter(tasks, cfg)
			var titles []string
			for _, item := range grouped {
				titles = append(titles, item.Title)
			}
			if got := strings.Join(titles, ", "); got != test.want {
				t.Fatalf("visible tasks = %q, want %q", got, test.want)
			}
			if done, total := grouped[0].PendingChildCount(cfg); done != 1 || total != 2 {
				t.Errorf("child progress = %d/%d, want 1/2", done, total)
			}
		})
	}
}

func TestTaskItemKeywordNesting(t *testing.T) {
	cfg := createTestConfig()
	root := &task.Task{Keyword: "COMPLETED", Title: "Sample title", Project: "test"}
	tasks := []*task.Task{root}
	for depth := 1; depth <= 12; depth++ {
		tasks = append(tasks, &task.Task{Keyword: "TODO", Title: root.Title, Project: root.Project, Parent: tasks[depth-1]})
	}
	tasks[1].Keyword = "DOING"
	longChild := &task.Task{Keyword: "COMPLETED", Title: root.Title, Parent: tasks[2]}
	root.Children = []*task.Task{tasks[1]}
	width := calculateKeywordColWidth(append(tasks, longChild))
	if width != 15 {
		t.Fatalf("keyword column width = %d, want 15", width)
	}
	for _, test := range []struct {
		task *task.Task
		want string
	}{
		{root, "◑  COMPLETED"},
		{tasks[1], "   ╰─ DOING"},
		{tasks[2], "      ╰─ TODO"},
		{tasks[3], "         ╰─ TODO"},
		{longChild, "   ╰─ …COMPLETED"},
		{tasks[4], "         ╰─ …TODO"},
		{tasks[12], "         ╰─ …TODO"},
	} {
		item := NewTaskItem(cfg, test.task, 6, width, 5, 40, false)
		row := ansi.Strip(item.render(false, true))
		prefix, _, found := strings.Cut(row, root.Title)
		if !found || !strings.HasPrefix(prefix[7:], test.want) {
			t.Errorf("row = %q, want keyword area starting with %q", row, test.want)
		}
		if got := ansi.StringWidth(prefix); got != 34 {
			t.Errorf("row %q: title starts at column %d, want 34", row, got)
		}
	}
	if indent, keyword := nestedKeyword(tasks[4], 16); indent != 12 || keyword != "TODO" {
		t.Errorf("wider column: got indent %d and keyword %q, want 12 and TODO", indent, keyword)
	}
}

func TestTaskItemMarkdownRendering(t *testing.T) {
	cfg := createTestConfig()

	// Initialize colors
	InitializeColors(cfg)

	task := &task.Task{
		Keyword: "TODO",
		Title:   "This is **bold** and *italic* text with `code` and ~~strikethrough~~",
		Project: "test",
		Zettel:  "12345678901234",
	}

	item := taskItem{
		config:          cfg,
		task:            task,
		projectColWidth: 10,
		keywordColWidth: 10,
		verbose:         false,
	}

	// Test Title rendering
	title := item.Title()

	// Check that markdown syntax is not present in the output
	if strings.Contains(title, "**") || strings.Contains(title, "*") ||
		strings.Contains(title, "~~") || strings.Contains(title, "`") {
		t.Errorf("Title() should remove markdown syntax, got %v", title)
	}

	// Test render with indicator padding
	rendered := item.render(false, true)

	// Check that markdown syntax is not present in the output
	if strings.Contains(rendered, "**") || strings.Contains(rendered, "*") ||
		strings.Contains(rendered, "~~") || strings.Contains(rendered, "`") {
		t.Errorf("render() should remove markdown syntax, got %v", rendered)
	}
}
