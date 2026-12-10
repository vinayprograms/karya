package main

import (
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
)

func TestWindowColors(t *testing.T) {
	saved := colors
	defer func() { colors = saved }()
	colors.pastDateColor = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	colors.todayDateColor = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	colors.dateColor = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	today := time.Now()
	for _, tc := range []struct {
		first, last int
		want        lipgloss.Style
	}{{-3, -1, colors.pastDateColor}, {-1, 1, colors.todayDateColor}, {1, 3, colors.dateColor}} {
		raw := today.AddDate(0, 0, tc.first).Format(time.DateOnly) + ".." + today.AddDate(0, 0, tc.last).Format(time.DateOnly)
		if getDateStyle(raw, true).GetForeground() != tc.want.GetForeground() {
			t.Fatal(raw)
		}
	}
}
