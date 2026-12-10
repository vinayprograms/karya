package pp

import (
	"fmt"
	"github.com/vinayprograms/karya/internal/config"
	"github.com/vinayprograms/karya/internal/task"
	"regexp"
	"slices"
	"strings"
	"time"
)

type authorSpan struct{ Class, Text string }

var authorWords = regexp.MustCompile(`\S+`)
var authorIssue = regexp.MustCompile(`^\[[A-Z]{2,}-[0-9]+\]$`)
var authorTag = regexp.MustCompile(`^#[A-Za-z0-9_-]+`)
var authorHistory = regexp.MustCompile(`^(?:CLOCK: .+|LOG\((?:[A-Z_]+ -> [A-Z_]+|scheduled|due)\): .+)`)

var authorMarkdown = regexp.MustCompile("(?m)^\\s{0,3}(#{1,6} |[-*+] |[0-9]+\\. |> |```|~~~)|`[^`\\n]+`|\\*\\*[^*\\n]+\\*\\*|\\*[^*\\n]+\\*|\\[[^]\\n]+\\]\\([^ )\\n]+\\)")

func appendMarkdown(out []authorSpan, text string) []authorSpan {
	at := 0
	for _, m := range authorMarkdown.FindAllStringIndex(text, -1) {
		out = append(out, authorSpan{"", text[at:m[0]]}, authorSpan{"markdown", text[m[0]:m[1]]})
		at = m[1]
	}
	return append(out, authorSpan{"", text[at:]})
}
func highlightAuthor(c *config.Config, source string, today time.Time) (out []authorSpan) {
	for _, line := range strings.SplitAfter(source, "\n") {
		at := 0
		for _, word := range authorWords.FindAllStringIndex(line, -1) {
			i, j := word[0], word[1]
			if i < at {
				continue
			}
			s := line[i:j]
			class := ""
			if strings.HasSuffix(s, ":") {
				k := strings.TrimSuffix(s, ":")
				switch task.KeywordStatus(c, k) {
				case task.Active:
					class = "active"
				case task.InProgress:
					class = "progress"
				case task.Someday:
					class = "someday"
				case task.Events:
					class = "event"
				case task.Completed:
					class = "complete"
					j = len(strings.TrimSuffix(line, "\n"))
				}
			}
			switch {
			case class != "":
			case authorHistory.MatchString(line[i:]):
				class = "history"
				j = len(strings.TrimSuffix(line, "\n"))
			case s == ">>" && strings.HasPrefix(line[i:], ">> ") && strings.TrimSpace(line[j:]) != "":
				class = "assignee"
				j = len(strings.TrimSuffix(line, "\n"))
			case authorIssue.MatchString(s):
				class = "issue"
			case authorTag.MatchString(s):
				tag := authorTag.FindString(s)
				class = "tag"
				j = i + len(tag)
				if slices.Contains(c.Todo.SpecialTags, tag) || slices.Contains(c.Todo.SpecialTags, tag[1:]) {
					class = "special"
				}
			case strings.HasPrefix(s, "@s:") || strings.HasPrefix(s, "@d:") || len(s) > 1 && s[0] == '@' && s[1] >= '0' && s[1] <= '9':
				class = "date"
				value := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(s, "@"), "s:"), "d:")
				if d, e := task.ParseSchedule(value); e == nil {
					lo, hi := d.Bounds()
					day := today.Format(time.DateOnly)
					if day >= lo.Format(time.DateOnly) {
						class = "current"
						if day > hi.Format(time.DateOnly) {
							class = "past"
						}
					}
				}
			default:
				continue
			}
			out = append(appendMarkdown(out, line[at:i]), authorSpan{class, line[i:j]})
			at = j
		}
		out = appendMarkdown(out, line[at:])
	}
	return out
}

func (a *authorService) AuthorTheme() string {
	c := a.cfg.Colors
	var light, dark strings.Builder
	for _, p := range [][2]string{{"assignee", c.AssigneeColor}, {"tag", c.TagColor}, {"special", c.SpecialTagColor}, {"date", c.DateColor}, {"past", c.PastDateColor}, {"current", c.TodayDateColor}, {"history", c.CompletedColor}} {
		if p[1] == "" {
			continue
		}
		l, d := themeColor(p[1])
		fmt.Fprintf(&light, ".%s{color:%s}", p[0], l)
		fmt.Fprintf(&dark, ".%s{color:%s}", p[0], d)
	}
	if c.AssigneeBgColor != "" {
		l, d := themeColor(c.AssigneeBgColor)
		fmt.Fprintf(&light, ".assignee{background-color:%s;color:white}", l)
		fmt.Fprintf(&dark, ".assignee{background-color:%s;color:#16191d}", d)
	}
	return light.String() + "@media(prefers-color-scheme:dark){" + dark.String() + "}"
}
