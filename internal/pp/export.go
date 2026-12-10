package pp

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"errors"
	"html/template"
	"net/http"
)

// ExportRow contains only reviewed display text, never source records. GroupKey
// distinguishes identically named sources without exposing their identities.
type ExportRow struct {
	Title, Status, Scheduled, Deadline, GroupTitle string
	GroupKey                                       int
}
type exportGroup struct {
	N    int
	Name string
	Rows []ExportRow
}

const snapshotCSS = `:root{color-scheme:light dark}body{font:1rem/1.6 system-ui,sans-serif;max-width:64rem;margin:auto;padding:1rem;overflow-wrap:anywhere}a{text-decoration:underline}a:focus-visible,summary:focus-visible{outline:3px solid currentColor;outline-offset:2px}summary{cursor:pointer;font-weight:bold}.paper{display:none}@media forced-colors:active{a{color:LinkText}}@media print{details,nav,a{display:none}.paper{display:block}body{color:black;background:white}}`

var snapshotPolicy = func() string {
	h := sha256.Sum256([]byte(snapshotCSS))
	return "default-src 'none'; script-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(h[:]) + "'; connect-src 'none'; base-uri 'none'; form-action 'none'; object-src 'none'"
}()

//go:embed export.html
var snapshotSource string
var snapshotTemplate = template.Must(template.New("snapshot").Parse(snapshotSource))
var ErrExportLimit = errors.New("narrow the export scope")

type snapshotBuffer struct {
	bytes.Buffer
	ctx context.Context
}

func (b *snapshotBuffer) Write(p []byte) (int, error) {
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) > 8<<20-b.Len() {
		return 0, ErrExportLimit
	}
	return b.Buffer.Write(p)
}

// WriteSnapshot emits attachment headers only after rendering succeeds. The
// caller must select and authorize rows before invoking this function.
func WriteSnapshot(ctx context.Context, w http.ResponseWriter, rows []ExportRow, grouped bool) error {
	if len(rows) > 10000 {
		return ErrExportLimit
	}
	groups := []exportGroup{}
	indexes := map[int]int{}
	for _, r := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		k, name := 0, "Tasks"
		if grouped {
			k, name = r.GroupKey, r.GroupTitle
		}
		i, ok := indexes[k]
		if !ok {
			i = len(groups)
			indexes[k] = i
			groups = append(groups, exportGroup{N: i + 1, Name: name})
		}
		groups[i].Rows = append(groups[i].Rows, r)
	}
	b := snapshotBuffer{ctx: ctx}
	err := snapshotTemplate.Execute(&b, struct {
		Policy  string
		CSS     template.CSS
		Grouped bool
		Groups  []exportGroup
	}{snapshotPolicy, template.CSS(snapshotCSS), grouped, groups})
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="plan.html"`)
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", snapshotPolicy+"; frame-ancestors 'none'")
	_, err = w.Write(b.Bytes())
	return err
}
