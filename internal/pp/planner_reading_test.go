package pp

import (
	"github.com/vinayprograms/karya/internal/config"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReadingAndUrgency(t *testing.T) {
	spans := readingInline("<script> `code` **bold** *em* [web](https://example.org) [local](#here) [bad](javascript:alert) [broken](%) [id]")
	var kinds []string
	for _, s := range spans {
		kinds = append(kinds, s.Kind)
		if s.URL != "" && strings.HasPrefix(s.URL, "javascript:") {
			t.Fatal(s)
		}
	}
	if strings.Join(kinds, ",") == "" {
		t.Fatal(spans)
	}
	day := time.Date(2026, 6, 3, 0, 0, 0, 0, time.Local)
	for _, x := range []struct{ raw, field, want string }{{"bad!!", "schedule", ""}, {"2026-06-04", "schedule", "Future schedule"}, {"2026-06-02..2026-06-04", "deadline", "Current deadline"}, {"2026-06-02", "deadline", "Overdue deadline"}, {"2026-06-02", "schedule", "Past schedule"}} {
		if got := dateUrgency(x.raw, x.field, day); got != x.want {
			t.Fatal(got, x)
		}
	}
}
func TestPlannerTheme(t *testing.T) {
	for _, raw := range []string{"", "red", "#xx1122", "#a32020", "#aa00aa", "#00aaaa", "#246b35", "#795400", "#1849a9", "#753476", "#16666b", "#535866", "3"} {
		a, b := themeColor(raw)
		if len(a) != 7 || len(b) != 7 {
			t.Fatal(raw)
		}
	}
	r := NewStoreReader(plannerDB{}, &config.Config{})
	w := httptest.NewRecorder()
	NewPlanner(r, time.Now).ServeHTTP(w, httptest.NewRequest("GET", "/static/planner.css", nil))
	if !strings.Contains(w.Body.String(), ".active{color:") {
		t.Fatal(w.Body.String())
	}
}
