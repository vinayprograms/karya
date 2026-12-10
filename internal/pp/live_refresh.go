package pp

import (
	_ "embed"
	"net/http"
	"strconv"
)

//go:embed static/refresh.js
var refreshScript []byte

type generations interface{ Generation() uint64 }

func (r *storeReader) Generation() uint64 {
	if s, ok := r.db.(generations); ok {
		return s.Generation()
	}
	return 0
}
func registerRefresh(mux *http.ServeMux, r PlannerReader) func() string {
	g, ok := r.(generations)
	if !ok {
		return func() string { return "" }
	}
	current := func() string { return strconv.FormatUint(g.Generation(), 10) }
	mux.HandleFunc("GET /changes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(current()))
	})
	mux.HandleFunc("GET /static/refresh.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript")
		w.Write(refreshScript)
	})
	return current
}
