package pp

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type liveReader struct{ plannerFixture }

func (liveReader) Generation() uint64 { return 17 }

type liveStorage struct{ PlannerStorage }

func (liveStorage) Generation() uint64 { return 8 }
func TestReadOnlyRefreshHint(t *testing.T) {
	h := NewPlanner(liveReader{}, time.Now)
	for path, marker := range map[string]string{"/": "data-generation=\"17\"", "/changes": "17", "/static/refresh.js": "Refresh this view"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), marker) {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	if (&storeReader{}).Generation() != 0 || (&storeReader{db: liveStorage{}}).Generation() != 8 {
		t.Fatal("generation not delegated")
	}
	b, _ := authorFiles.ReadFile("templates/author.html")
	if strings.Contains(string(b), "refresh.js") {
		t.Fatal("editor must not poll or reload")
	}
}
