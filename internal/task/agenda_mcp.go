package task

import (
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type AgendaQuery struct {
	Start            string `json:"start" jsonschema:"first local ISO day (inclusive)"`
	End              string `json:"end" jsonschema:"last local ISO day (inclusive)"`
	IncludeOverdue   bool   `json:"include_overdue,omitempty"`
	IncludeCompleted bool   `json:"include_completed,omitempty"`
}

type AgendaOccurrence struct {
	Day         string   `json:"day" jsonschema:"day on which the agenda displays this occurrence"`
	Task        TaskInfo `json:"task"`
	SourceToken string   `json:"source_token,omitempty" jsonschema:"raw schedule payload, including both endpoints of a window"`
	DueWindow   bool     `json:"due_window,omitempty"`
	Deadline    bool     `json:"deadline,omitempty"`
	Overdue     bool     `json:"overdue,omitempty"`
}
type AgendaResult struct {
	Items []AgendaOccurrence `json:"items"`
}

func (s *MCPServer) agenda(_ context.Context, _ *mcp.CallToolRequest, q AgendaQuery) (*mcp.CallToolResult, AgendaResult, error) {
	start, err1 := time.ParseInLocation(time.DateOnly, q.Start, time.Local)
	end, err2 := time.ParseInLocation(time.DateOnly, q.End, time.Local)
	if err1 != nil || err2 != nil || end.Before(start) {
		return nil, AgendaResult{}, fmt.Errorf("expected ordered ISO days for start and end")
	}
	days, err := QueryAgenda(s.config, start, end, q.IncludeOverdue)
	if err != nil {
		return nil, AgendaResult{}, err
	}
	result := AgendaResult{Items: []AgendaOccurrence{}}
	for _, d := range days {
		if d.Date.Before(start) || d.Date.After(end) {
			continue
		}
		for _, item := range d.Items {
			if item.IsCompleted && !q.IncludeCompleted {
				continue
			}
			row := AgendaOccurrence{Day: d.Date.Format(time.DateOnly), Task: s.taskToInfo(item.Task), Deadline: item.IsDeadline, DueWindow: item.DueWindow, Overdue: item.IsOverdue}
			if item.Schedule != nil {
				row.SourceToken = item.Schedule.Raw
			}
			result.Items = append(result.Items, row)
		}
	}
	return nil, result, nil
}
