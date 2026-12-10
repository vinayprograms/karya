package pp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type contextAuthor struct{ t *testing.T }

func (c contextAuthor) OpenAuthor(r *http.Request, _ string) (AuthorForm, int) {
	token := CSRFToken(r)
	if token == "" {
		c.t.Fatal("missing guarded author context")
	}
	return AuthorForm{Source: true, CSRF: token, Draft: "draft", Save: "/projects/p/zettels/z/save"}, 200
}
func (c contextAuthor) SubmitAuthor(r *http.Request, _ string) (AuthorForm, int, string) {
	if CSRFToken(r) == "" {
		c.t.Fatal("missing guarded submit context")
	}
	return AuthorForm{Source: true, Draft: "draft"}, 200, ""
}
func TestPlannerAuthorCSRFContext(t *testing.T) {
	h := Guard("http://127.0.0.1:4321", NewPlanner(plannerFixture{}, time.Now, func(m *http.ServeMux) { RegisterAuthorRoutes(m, contextAuthor{t}) }))
	for _, path := range []string{"/projects/p/zettels/z", "/projects/p/zettels/z/edit", "/projects/p/zettels/z/tasks/new", "/projects/p/zettels/z/tasks/t/edit"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:4321"+path, nil))
		if w.Code != 200 || len(w.Result().Cookies()) == 0 {
			t.Fatal(path, w.Code)
		}
		if strings.HasSuffix(path, "/edit") || strings.HasSuffix(path, "/new") {
			if !strings.Contains(w.Body.String(), `name="csrf" value="`) {
				t.Fatal("missing form token")
			}
			if strings.Contains(w.Body.String(), "refresh.js") {
				t.Fatal("editor polling")
			}
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1:4321/projects/p/zettels/z/save", strings.NewReader("source=draft")))
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
