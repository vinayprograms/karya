package pp

import (
	"github.com/vinayprograms/karya/internal/task"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type readingSpan struct{ Kind, Text, URL string }

var readingTokens = regexp.MustCompile("`[^`]+`|\\*\\*[^*]+\\*\\*|\\*[^*]+\\*|\\[[^]\\n]+\\]\\([^)\\n]+\\)")

// readingInline never trusts source HTML. Links are opt-in local anchors or
// absolute HTTP(S); identifiers and unresolved references remain literal.
func readingInline(text string) (out []readingSpan) {
	at := 0
	for _, m := range readingTokens.FindAllStringIndex(text, -1) {
		out = append(out, readingSpan{Text: text[at:m[0]]})
		v := text[m[0]:m[1]]
		s := readingSpan{Text: v}
		switch {
		case strings.HasPrefix(v, "`"):
			s.Kind = "code"
			s.Text = v[1 : len(v)-1]
		case strings.HasPrefix(v, "**"):
			s.Kind = "strong"
			s.Text = v[2 : len(v)-2]
		case strings.HasPrefix(v, "*"):
			s.Kind = "em"
			s.Text = v[1 : len(v)-1]
		default:
			i := strings.Index(v, "](")
			raw := v[i+2 : len(v)-1]
			u, e := url.Parse(raw)
			if e == nil && (strings.HasPrefix(raw, "#") || ((u.Scheme == "https" || u.Scheme == "http") && u.Host != "")) {
				s.Kind = "link"
				s.Text = v[1:i]
				s.URL = raw
			}
		}
		out = append(out, s)
		at = m[1]
	}
	return append(out, readingSpan{Text: text[at:]})
}
func dateUrgency(raw, field string, today time.Time) string {
	d, e := task.ParseSchedule(raw)
	if e != nil {
		return ""
	}
	lo, hi := d.Bounds()
	day := today.Format(time.DateOnly)
	if day < lo.Format(time.DateOnly) {
		return "Future " + field
	}
	if day <= hi.Format(time.DateOnly) {
		return "Current " + field
	}
	if field == "deadline" {
		return "Overdue deadline"
	}
	return "Past schedule"
}
