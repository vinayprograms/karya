# Atlas migration: offline Program preview

From the repository root:

```sh
mkdir -p bin/program-demo
PROGRAM_QA_DIR="$PWD/bin/program-demo" go test ./internal/pp -run '^TestProgramVisualFixture$' -count=1
```

Open `bin/program-demo/program.html` as a local file. No pp process, listener, populated notes or network is needed. The test renders the real project landing page using the real Markdown reader and handler at June 1, 2026. Styles and the decorative dependency script are embedded; live refresh is removed. Lane disclosures work offline. Application navigation, edit and filter links require a running planner and are not part of this standalone demo.

Three Markdown notes beside this file represent discovery, engineering and cutover. Check that the adapter starts June 8, before its design predecessor finishes June 10; that parity checks run June 17–19 with a separate deadline on the 19th; and that the retrospective sits in the unscheduled backlog without a bar. Collapse the delivery lane to hide its three tasks.

## Offline rendering checks

```sh
f=internal/pp/testdata/release
python3 "$f/program-render.py" bin/program-demo/program.html bin/program-demo/geometry.png
python3 "$f/program-html-proof.py" bin/program-demo/program.html bin/program-demo/html-render.png
```

The first command requires Beautiful Soup and `rsvg-convert`. It validates all nine sheet/track pairs, calendar columns, inclusive spans, deadline columns, the late predecessor and the undated backlog against actual rendered HTML and the embedded position classes, then draws a geometry proof. `geometry.png` is that diagram, **not a browser screenshot**. The second requires PyMuPDF: `html-render.png` is the untouched HTML rendered with MuPDF 1.28. Its CSS parser warns about `calc()` and does not faithfully render the grid. Neither fallback certifies browser layout, sticky scrolling, responsive behavior or the JavaScript connectors. Chromium was blocked by the environment's command policy; no browser workaround was used.
