package pp

import (
	"bytes"
	"strings"
	"testing"
)

func TestAuthorInspectorReadingOrder(t *testing.T) {
	form := AuthorForm{Task: true, Existing: true, Preview: "/preview", Save: "/save", Back: "/project"}
	var page bytes.Buffer
	if err := authorPage.Execute(&page, form); err != nil {
		t.Fatal(err)
	}
	remaining := page.String()
	for _, marker := range []string{`href="#main"`, `<main id="main">`, `<form method="post" action="/save">`, `<legend>Task</legend>`, `<label>Title `, `<label>Status `, `<legend>Scheduled</legend>`, `Replace or clear schedule`, `<legend>Deadline</legend>`, `Replace or clear deadline`, `<legend>Optional metadata</legend>`, `Replace metadata`, `formaction="/preview">Preview`, `type="submit">Save`, `href="/project">Cancel`} {
		_, after, found := strings.Cut(remaining, marker)
		if !found {
			t.Fatalf("missing or out-of-order inspector control: %s", marker)
		}
		remaining = after
	}
}

func TestAuthorSourceInspector(t *testing.T) {
	var page bytes.Buffer
	if err := authorPage.Execute(&page, AuthorForm{Source: true, Draft: "# draft", Revision: "r1"}); err != nil {
		t.Fatal(err)
	}
	html := page.String()
	if !strings.Contains(html, `<label>Markdown source <textarea`) || !strings.Contains(html, "\n# draft</textarea>") || !strings.Contains(html, `name="revision" value="r1"`) || strings.Contains(html, `<legend>Task</legend>`) {
		t.Fatal("source editor must retain the labeled draft and revision without task fields")
	}
}
