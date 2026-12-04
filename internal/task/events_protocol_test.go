package task

import (
	"fmt"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestEventProtocol(t *testing.T) {
	cfg := fixture(t, "EVENT: launch @2026-11-20+1d\nTODO: work\n")
	server := NewMCPServer(cfg)
	incoming, outgoing := mcp.NewInMemoryTransports()
	connection, err := server.server.Connect(t.Context(), incoming, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "regression", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), outgoing, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, tool := range tools.Tools {
		found[tool.Name] = true
		for _, key := range []string{"show_routines", "show_containers"} {
			if strings.Contains(fmt.Sprint(tool.InputSchema), key) {
				t.Errorf("%s advertises obsolete input %s", tool.Name, key)
			}
		}
		if strings.Contains(fmt.Sprint(tool.OutputSchema), "container_count") {
			t.Errorf("%s advertises obsolete container count", tool.Name)
		}
	}
	for _, name := range []string{"list_events", "schedule_event", "refresh_events"} {
		if !found[name] {
			t.Fatalf("missing tool %s", name)
		}
	}
	for _, tc := range []struct {
		name   string
		args   map[string]any
		want   string
		absent string
	}{
		{name: "list_events", want: "launch", absent: "work"},
		{name: "list_tasks", want: "work", absent: "launch"},
		{name: "filter_tasks", args: map[string]any{"filter": ""}, want: "work", absent: "launch"},
		{name: "count_tasks", want: "count:1", absent: "container"},
		{name: "get_keywords", want: "Events", absent: "Containers"},
		{name: "refresh_events"},
	} {
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tc.name, Arguments: tc.args})
		if err != nil || result.IsError {
			t.Fatalf("%s: %+v, %v", tc.name, result, err)
		}
		content := fmt.Sprint(result.StructuredContent)
		if !strings.Contains(content, tc.want) || (tc.absent != "" && strings.Contains(content, tc.absent)) {
			t.Errorf("%s: got %s; want %q and not %q", tc.name, content, tc.want, tc.absent)
		}
	}
}
