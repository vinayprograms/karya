#!/bin/sh
# Run from the checkout root after make build.
set -eu
f=internal/pp/testdata/release
d=$(mktemp -d)
trap 'rm -rf "$d"' EXIT
python3 "$f/fixture.py" "$d/f"
go build -o "$d/query-agenda" "$f/agenda.go"
export HOME="$d/f/home" PROJECTS="$d/f/projects" TZ=UTC NO_COLOR=1
bin/note Launch ls > "$d/note"
bin/todo ls Launch > "$d/todo"
"$d/query-agenda" > "$d/agenda"
diff -u "$f/note-ls.txt" "$d/note"
diff -u "$f/todo-ls.txt" "$d/todo"
diff -u "$f/agenda-now.txt" "$d/agenda"
