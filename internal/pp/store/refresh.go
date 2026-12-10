package store

import "sync"

// Changes returns a coalescing hint to refetch after a successful local write.
// The caller must unsubscribe when its view closes. No source bytes are cached.
func (s *Store) Changes() (<-chan struct{}, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := make(chan struct{}, 1)
	if s.views == nil {
		s.views = map[chan struct{}]bool{}
	}
	s.views[ch] = true
	var once sync.Once
	return ch, func() { once.Do(func() { s.mu.Lock(); defer s.mu.Unlock(); delete(s.views, ch); close(ch) }) }
}
func (s *Store) notify() {
	s.generation++
	for ch := range s.views {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// RebuildIndex repairs the derived index from eligible files after a saved-source warning.
func (s *Store) RebuildIndex(pid string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, d, e := s.project(pid)
	if e != nil {
		return e
	}
	defer d.Close()
	guard, e := lock(d)
	if e != nil {
		return ErrUnavailable
	}
	defer guard.Close()
	a, e := openDirectory(s.root, d, "notes")
	if e != nil {
		return ErrUnavailable
	}
	defer a.Close()
	r := Result{}
	s.index(p, d, a, &r)
	if len(r.Warnings) > 0 {
		return ErrUnavailable
	}
	s.notify()
	return nil
}
