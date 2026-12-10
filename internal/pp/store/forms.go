package store

import (
	"sync"
	"time"
)

// Forms holds only bounded creation tickets, never browser drafts. Use one per server.
type Forms struct {
	mu      sync.Mutex
	tickets map[string]ticket
	now     func() time.Time
}
type ticket struct {
	context, project string
	expires          time.Time
	result           Result
}

func NewForms() *Forms { return &Forms{tickets: map[string]ticket{}, now: time.Now} }
func (f *Forms) Issue(context, project string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	n := 0
	for id, v := range f.tickets {
		if !now.Before(v.expires) {
			delete(f.tickets, id)
		} else if v.context == context {
			n++
		}
	}
	if context == "" || project == "" || n >= 128 || len(f.tickets) >= 4096 {
		return "", ErrUnavailable
	}
	for {
		id := token()
		if _, ok := f.tickets[id]; !ok {
			f.tickets[id] = ticket{context: context, project: project, expires: now.Add(10 * time.Minute)}
			return id, nil
		}
	}
}
func (f *Forms) Create(s *Store, context, project, id, title string) (Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.tickets[id]
	if !ok || v.context != context || v.project != project || !f.now().Before(v.expires) {
		return Result{}, ErrConflict
	}
	if v.result.FileID != "" {
		return v.result, nil
	}
	r, e := s.CreateZettel(project, title)
	if e == nil {
		v.result = r
		f.tickets[id] = v
	}
	return r, e
}
