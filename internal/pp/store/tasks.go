package store

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"github.com/vinayprograms/karya/internal/task"
	"strings"
)

type TaskFields struct{ Keyword, Title, Scheduled, Due *string }
type Task struct {
	ID string
	*task.Task
}

func (s *Store) parsed(fid, rev string, b []byte) []Task {
	ts, _ := task.ParseSource(s.cfg, bytes.NewReader(b), "", "", "")
	out := make([]Task, 0, len(ts))
	for _, t := range ts {
		h := hmac.New(sha256.New, []byte(s.secret))
		fmt.Fprintf(h, "%s:%s:%d", fid, rev, t.LineNum)
		out = append(out, Task{base64.RawURLEncoding.EncodeToString(h.Sum(nil)[:16]), t})
	}
	return out
}
func (s *Store) Tasks(pid, fid, rev string) ([]Task, error) {
	d, e := s.Read(pid, fid)
	if e != nil {
		return nil, e
	}
	if rev != d.Revision {
		return nil, ErrConflict
	}
	return s.parsed(fid, rev, d.Bytes), nil
}
func (s *Store) fields(f TaskFields) error {
	for _, p := range []*string{f.Title, f.Keyword, f.Scheduled, f.Due} {
		if p != nil && strings.ContainsAny(*p, "\x00\r\n") {
			return ErrInvalid
		}
	}
	if f.Title != nil && strings.TrimSpace(*f.Title) == "" || f.Keyword != nil && !task.IsKeywordValid(s.cfg, *f.Keyword) {
		return ErrInvalid
	}
	for _, p := range []*string{f.Scheduled, f.Due} {
		if p != nil && *p != "" {
			if _, e := task.ParseSchedule(*p); e != nil {
				return ErrInvalid
			}
		}
	}
	return nil
}
func dates(line string, f TaskFields) (string, error) {
	var a, b string
	if f.Scheduled != nil {
		a = *f.Scheduled
	}
	if f.Due != nil {
		b = *f.Due
	}
	v, e := task.EditDateTokens(line, a, b, f.Scheduled != nil && a == "", f.Due != nil && b == "")
	if e != nil {
		return "", ErrInvalid
	}
	return v, nil
}
func (s *Store) AppendTask(pid, fid, rev string, f TaskFields) (Result, error) {
	return s.mutate(pid, fid, rev, func(b []byte) ([]byte, error) {
		if s.fields(f) != nil || f.Keyword == nil || f.Title == nil {
			return nil, ErrInvalid
		}
		line, e := dates(*f.Keyword+": "+*f.Title, f)
		if e != nil {
			return nil, e
		}
		nl := "\n"
		if i := bytes.IndexByte(b, '\n'); i > 0 && b[i-1] == '\r' {
			nl = "\r\n"
		}
		if bytes.HasSuffix(b, []byte("\n")) {
			return append(b, line+nl...), nil
		}
		return append(b, nl+line...), nil
	})
}
func (s *Store) EditTask(pid, fid, rev, tid string, f TaskFields) (Result, error) {
	return s.mutate(pid, fid, rev, func(b []byte) ([]byte, error) {
		if e := s.fields(f); e != nil {
			return nil, e
		}
		for _, t := range s.parsed(fid, rev, b) {
			if t.ID != tid {
				continue
			}
			lines := strings.Split(string(b), "\n")
			line := lines[t.LineNum-1]
			if f.Title != nil && *f.Title != t.Title {
				if t.Title == "" || strings.Count(t.RawTitle, t.Title) != 1 || strings.Count(line, t.RawTitle) != 1 {
					return nil, ErrInvalid
				}
				line = strings.Replace(line, t.RawTitle, strings.Replace(t.RawTitle, t.Title, *f.Title, 1), 1)
			}
			if f.Keyword != nil {
				if task.KeywordStatus(s.cfg, *f.Keyword) == task.Completed && task.HasActiveChildren(t.Task, s.cfg) {
					return nil, ErrConflict
				}
				_, off := task.StripLinePrefix(line)
				line = line[:off] + *f.Keyword + line[off+len(t.Keyword):]
			}
			v, e := dates(line, f)
			if e != nil {
				return nil, e
			}
			lines[t.LineNum-1] = v
			return []byte(strings.Join(lines, "\n")), nil
		}
		return nil, ErrNotFound
	})
}
