package task

import (
	"testing"

	"github.com/vinayprograms/karya/internal/jira"
)

func TestAppendNewJiraTaskUsesStatusRegardlessOfIssueType(t *testing.T) {
	for _, tt := range []struct {
		issueType, status, category, wantKeyword string
		wantStatus                               Status
	}{
		{"Epic", "To Do", "new", "TODO", Active},
		{"Initiative", "In Review", "indeterminate", "DOING", InProgress},
		{"Epic", "Closed", "done", "DONE", Completed},
	} {
		t.Run(tt.issueType+"/"+tt.status, func(t *testing.T) {
			cfg := createTestConfig()
			cfg.Directories.Karya = t.TempDir()
			cfg.Directories.Projects = cfg.Directories.Karya
			cfg.Jira.StatusMap = map[string]string{"In Review": "DOING"}
			issue := &jira.Issue{
				Key: "PROJ-1",
				Fields: jira.IssueFields{
					Summary:   "Plan the next release",
					IssueType: jira.IssueType{Name: tt.issueType},
					Status: jira.Status{
						Name:           tt.status,
						StatusCategory: jira.StatusCategory{Key: tt.category},
					},
				},
			}
			if err := appendNewTask(cfg, issue, nil, "https://jira.example.com"); err != nil {
				t.Fatal(err)
			}
			tasks, err := ProcessFile(cfg, cfg.GetInboxFilePath())
			if err != nil {
				t.Fatal(err)
			}
			work, events := Partition(tasks, cfg)
			if len(work) != 1 || len(events) != 0 {
				t.Fatalf("got %d work tasks and %d events, want one work task", len(work), len(events))
			}
			got := work[0]
			if got.ID != issue.Key || got.Keyword != tt.wantKeyword || got.Status(cfg) != tt.wantStatus {
				t.Errorf("got %s with keyword %q and status %v; want %s with keyword %q and status %v", got.ID, got.Keyword, got.Status(cfg), issue.Key, tt.wantKeyword, tt.wantStatus)
			}
		})
	}
}
