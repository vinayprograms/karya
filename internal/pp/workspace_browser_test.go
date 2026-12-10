package pp

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Opt-in: see docs/pp-workspace-design.md. No planner listener or network fixtures.
func TestWorkspaceChromium(t *testing.T) {
	if os.Getenv("BROWSER_BINARY") == "" {
		t.Skip("set BROWSER_BINARY to enable browser acceptance")
	}
	dir := t.TempDir()
	h := NewPlanner(plannerFixture{}, func() time.Time { return time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC) })
	render := func(path string) string {
		t.Helper()
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest("GET", path, nil))
		if r.Code != 200 {
			t.Fatalf("%s: %d", path, r.Code)
		}
		return r.Body.String()
	}
	save := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	save("planner.css", render("/static/planner.css"))
	for _, view := range []string{"grid", "board", "timeline", "agenda", "list"} {
		path := "/projects/p?view=" + view
		save(view+".html", strings.ReplaceAll(render(path), `href="/static/planner.css"`, `href="planner.css"`))
	}
	cmd := exec.Command("node", "testdata/release/workspace-browser.cjs", dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Log(string(out))
}
