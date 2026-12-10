package pp

import (
	"errors"
	"github.com/vinayprograms/karya/internal/pp/store"
	"github.com/vinayprograms/karya/internal/task"
	"regexp"
	"strings"
)

var authorName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func (f AuthorForm) newLine() (string, error) {
	line := f.Status + ": "
	bad := errors.New("Use one line for metadata and letters, digits, hyphens or underscores for identifiers.")
	for _, s := range []string{f.TaskID, f.Tags, f.Dependencies, f.Assignee} {
		if strings.ContainsAny(s, "\r\n\x00") {
			return "", bad
		}
	}
	if f.TaskID != "" {
		if !authorName.MatchString(f.TaskID) {
			return "", bad
		}
		line += "[" + f.TaskID + "] "
	}
	line += f.Title
	for _, pair := range [][2]string{{"^", f.Dependencies}, {"#", f.Tags}} {
		for _, v := range strings.Fields(pair[1]) {
			if !authorName.MatchString(v) {
				return "", bad
			}
			line += " " + pair[0] + v
		}
	}
	if f.Assignee != "" {
		line += " >> " + f.Assignee
	}
	return line, nil
}
func (a *authorService) child(d store.Document, z, id, line, sep string) (string, error) {
	lines := strings.Split(string(d.Bytes), "\n")
	items, e := task.ParseSource(a.cfg, strings.NewReader(string(d.Bytes)), "", "", "")
	if e != nil {
		return "", e
	}
	for _, x := range items {
		i := x.LineNum - 1
		if AuthorTaskID(z, d.Revision, x.LineNum, lines[i]) != id {
			continue
		}
		prefix := lines[i][:len(lines[i])-len(strings.TrimLeft(lines[i], " \t"))] + "  - "
		if len(x.Children) > 0 {
			child := lines[x.Children[0].LineNum-1]
			_, n := task.StripLinePrefix(child)
			prefix = child[:n]
		}
		last := x
		for len(last.Children) > 0 {
			last = last.Children[len(last.Children)-1]
		}
		j := last.LineNum
		for j < len(lines) {
			s := strings.TrimRight(lines[j], "\r")
			if strings.TrimSpace(s) == "" {
				break
			}
			_, n := task.StripLinePrefix(s)
			if n <= x.IndentLevel {
				break
			}
			j++
		}
		front := strings.Join(lines[:j], "\n")
		if strings.HasSuffix(front, "\r") {
			front += "\n"
		} else {
			front += sep
		}
		return front + prefix + line + sep + strings.Join(lines[j:], "\n"), nil
	}
	return "", store.ErrConflict
}

// Replace metadata only when the original tokens can be located uniquely. All
// intervening prose, whitespace, date tokens and line prefix remain untouched.
func (a *authorService) metadata(line string, f AuthorForm) (string, error) {
	bad := errors.New("Ambiguous metadata; use Edit source.")
	old := task.ParseLine(a.cfg, line, "", "", "")
	if old == nil {
		return "", bad
	}
	if _, err := f.newLine(); err != nil {
		return "", err
	}
	tokens := []string{}
	if old.ID != "" {
		tokens = append(tokens, "["+old.ID+"]")
	}
	for _, s := range old.Tags {
		tokens = append(tokens, "#"+s)
	}
	for _, s := range old.References {
		tokens = append(tokens, "^"+s)
	}
	if old.Assignee != "" {
		tokens = append(tokens, ">> "+old.Assignee)
	}
	for _, token := range tokens {
		needle := " " + token
		i := strings.Index(line, needle)
		if i < 0 || strings.Count(line, needle) != 1 {
			return "", bad
		}
		end := i + len(needle)
		if end < len(line) && line[end] != 32 && line[end] != 9 {
			return "", bad
		}
		line = line[:i] + line[end:]
	}
	if f.TaskID != "" {
		i := strings.Index(line, old.Keyword+":") + len(old.Keyword) + 1
		line = line[:i] + " [" + f.TaskID + "]" + line[i:]
	}
	for _, pair := range [][2]string{{"^", f.Dependencies}, {"#", f.Tags}} {
		for _, s := range strings.Fields(pair[1]) {
			line += " " + pair[0] + s
		}
	}
	if f.Assignee != "" {
		line += " >> " + f.Assignee
	}
	parsed := task.ParseLine(a.cfg, line, "", "", "")
	if parsed == nil || parsed.Title != old.Title || parsed.ID != f.TaskID || parsed.Assignee != f.Assignee || strings.Join(parsed.Tags, " ") != strings.Join(strings.Fields(f.Tags), " ") || strings.Join(parsed.References, " ") != strings.Join(strings.Fields(f.Dependencies), " ") {
		return "", bad
	}
	return line, nil
}
