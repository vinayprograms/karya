// Run from the checkout with HOME and PROJECTS pointing at the release fixture.
package main

import (
	"fmt"
	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/task"
	"sort"
	"time"
)

func main() {
	c, err := config.Load()
	if err != nil {
		panic(err)
	}
	start := time.Date(2026, 1, 31, 0, 0, 0, 0, time.Local)
	days, err := task.QueryAgenda(c, start, start.AddDate(0, 0, 5), false)
	if err != nil {
		panic(err)
	}
	var rows []string
	for _, day := range days {
		for _, item := range day.Items {
			field := "scheduled"
			if item.DueWindow {
				field = "due-window"
			}
			if item.IsDeadline {
				field = "deadline"
			}
			rows = append(rows, fmt.Sprintf("%s %s %s", day.Date.Format("2006-01-02"), field, item.Task.Title))
		}
	}
	sort.Strings(rows)
	for _, row := range rows {
		fmt.Println(row)
	}
}
