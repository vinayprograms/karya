package pp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type authorStub struct{ op string }

func (s *authorStub) OpenAuthor(_ *http.Request, op string) (AuthorForm, int) {
	s.op = op
	return AuthorForm{Source: true, Draft: "</textarea><script>"}, 200
}
func (s *authorStub) SubmitAuthor(_ *http.Request, op string) (AuthorForm, int, string) {
	s.op = op
	if op == "save-task" {
		return AuthorForm{Notice: "Saved"}, 303, "/result"
	}
	return AuthorForm{Conflict: true, Latest: "<latest>", Draft: "<draft>"}, 409, ""
}
func TestAuthorRoutes(t *testing.T) {
	s := new(authorStub)
	mux := http.NewServeMux()
	RegisterAuthorRoutes(mux, s)
	for _, c := range []struct {
		method, path, op string
		status           int
	}{
		{"GET", "/new", "new-zettel", 200}, {"POST", "", "create-zettel", 409}, {"GET", "/z/edit", "edit-source", 200}, {"POST", "/z/preview", "preview-source", 409}, {"POST", "/z/save", "save-source", 409}, {"GET", "/z/tasks/new", "new-task", 200}, {"POST", "/z/tasks/preview", "preview-new-task", 409}, {"POST", "/z/tasks", "create-task", 409}, {"GET", "/z/tasks/id/edit", "edit-task", 200}, {"POST", "/z/tasks/id/preview", "preview-task", 409}, {"POST", "/z/tasks/id/save", "save-task", 303},
	} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(c.method, "/projects/p/zettels"+c.path, nil))
		if w.Code != c.status || s.op != c.op {
			t.Fatalf("%s: got %d %s", c.path, w.Code, s.op)
		}
		switch w.Code {
		case 303:
			if w.Header().Get("Location") != "/result" {
				t.Fatal(w.Header())
			}
		case 200:
			if !strings.Contains(w.Body.String(), "&lt;/textarea&gt;&lt;script&gt;") {
				t.Fatal(w.Body.String())
			}
		case 409:
			if !strings.Contains(w.Body.String(), "&lt;latest&gt;") || !strings.Contains(w.Body.String(), "&lt;draft&gt;") || strings.Contains(w.Body.String(), "<button") {
				t.Fatal(w.Body.String())
			}
		}
	}
}
