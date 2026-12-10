# Planner release checks

Run from the repository root on Linux. `make build` first. These optional checks need Python 3, Node 22+ and a controlling PTY; they do not install anything into the app or use your projects. `sh internal/pp/testdata/release/check.sh` compares note and todo listings and the agenda query used by the TUI. `agenda-before.txt` is the projection from 93bb179; `agenda-now.txt` adds only the six scheduled/due-window/deadline days for Ship. The separate Private project deliberately reuses Launch's zettel directory name.

```sh
f=internal/pp/testdata/release
python3 "$f/run.py" benchmark --size 100
python3 "$f/run.py" benchmark --size 1000
# Use a separate Playwright install with its engines and system dependencies.
# NODE_PATH should be its node_modules directory; BROWSER_BINARY optionally
# selects an existing executable for that engine.
ENGINE=chromium python3 "$f/run.py" browser
ENGINE=firefox python3 "$f/run.py" browser
ENGINE=webkit python3 "$f/run.py" browser
```

The browser check uses 320 CSS px with scripts both disabled and enabled. It compares a CRLF file against expected bytes after preview and save, changes the file via `todo transition`, verifies a stale web save returns 409 without losing the draft, and checks the downloaded snapshot offline. Chromium 150.0.7871.46 passed both modes. This is not a screen-reader or hardware-input certification. Firefox and WebKit could not launch on the measurement host: missing GTK3/Xcursor and GTK4/GStreamer libraries, respectively.

## Measurements (Linux amd64, Go 1.25.3, AMD EPYC 7642, ext4)

Warm p95 is the nearest-rank 95th percentile of 20 sequential first-page HTTP GETs after the initial project request. Times include response transfer, not browser paint. Header arrival approximates time to first byte. Cold means new process, **not** eviction of the filesystem cache. Each project contains ten tasks per zettel; each run includes a second, one-zettel project. Preview is one URL-encoded source draft just under 2 MiB. Peak resident memory is Linux `VmHWM` of pp alone. This shared runner does not establish local SSD performance.

| Zettels/tasks | Cold chooser | First plan | Warm p95 | Headers p95 | Preview | Peak RSS |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 100/1,000 | 39 ms | 29 ms | 28 ms | 23 ms | 403 ms | 45,084 KiB |
| 1,000/10,000 | 91 ms | 216 ms | 314 ms | 298 ms | 409 ms | 46,024 KiB |

**The larger case missed the 250 ms target.** Initial warm p95 on this host was 1,153 ms. A 15-iteration CPU profile showed 47% cumulative CPU in repeated regular-expression compilation. Moving constant expressions out of per-task parsing improved the measured result without introducing a cache. To repeat profiling, generate a fresh `fixture.py --size 1000` corpus, build `profile.go` as a standalone file, run it with `HOME` and `PROJECTS` set to that fixture's `home` and `projects` directories and pass an output profile pathname. Inspect with `go tool pprof -top -cum`.
