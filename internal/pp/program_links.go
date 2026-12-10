package pp

import (
	_ "embed"
	"net/http"
)

//go:embed static/program-links.js
var programLinksScript []byte

func registerProgramLinks(mux *http.ServeMux) {
	mux.HandleFunc("GET /static/program-links.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Write(programLinksScript)
	})
}
