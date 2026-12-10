//go:build linux || darwin

package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestLinkedZettelEditsTargetWithoutReplacingLink(t *testing.T) {
	storage, projectID, root, _ := setup(t)
	root = must(filepath.EvalSymlinks(root))
	collection := filepath.Join(root, ".collection")
	zettel := filepath.Join(collection, "20260101000000")
	ok(os.MkdirAll(zettel, 0700))
	ok(os.Symlink("../.collection", filepath.Join(root, "alpha", "notes")))
	ok(os.Symlink(filepath.Join(root, "alpha"), filepath.Join(root, "alias")))
	backingFile := filepath.Join(root, ".source.md")
	ok(os.WriteFile(backingFile, []byte("# Linked\nTODO: Original\n"), 0640))
	link := filepath.Join(zettel, "README.md")
	ok(os.Symlink("../../.source.md", link))
	projects := must(storage.Projects())
	if len(projects) != 3 || projects[0].Name != "alias" || projects[1].ID != projectID {
		t.Fatal(projects)
	}
	files, docs, err := storage.SnapshotSources(context.Background(), projectID)
	if err != nil || len(files) != 1 || files[0].Title != "Linked" {
		t.Fatal(files, err)
	}
	tasks := must(storage.Tasks(projectID, files[0].ID, docs[0].Revision))
	result := must(storage.EditTask(projectID, files[0].ID, docs[0].Revision, tasks[0].ID, TaskFields{Keyword: str("DONE")}))
	if got := string(must(os.ReadFile(backingFile))); got != "# Linked\nDONE: Original\n" {
		t.Fatal(got)
	}
	if got := must(os.Readlink(link)); got != "../../.source.md" {
		t.Fatal(got)
	}
	if got := must(storage.Read(projectID, result.FileID)).Revision; got != result.Revision {
		t.Fatal(got)
	}
}

func TestUnsafeLinksAndRetargetedEdits(t *testing.T) {
	storage, projectID, root, _ := setup(t)
	root = must(filepath.EvalSymlinks(root))
	outside := filepath.Join(t.TempDir(), "source.md")
	original := []byte("# Original\n")
	ok(os.WriteFile(outside, original, 0600))
	ok(os.WriteFile(filepath.Join(root, ".original.md"), original, 0600))
	ok(os.WriteFile(filepath.Join(root, ".other.md"), original, 0600))
	ok(os.Symlink(filepath.Dir(outside), filepath.Join(root, "escape")))
	ok(os.Symlink("loop", filepath.Join(root, "loop")))
	if projects := must(storage.Projects()); len(projects) != 2 {
		t.Fatal(projects)
	}
	zettel := filepath.Join(root, "alpha", "notes", "20260101000000")
	ok(os.MkdirAll(zettel, 0700))
	link := filepath.Join(zettel, "README.md")
	ok(os.Symlink("../../../.original.md", link))
	file := must(storage.Files(projectID))[0]
	defer swap(&syncFile, func(file *os.File) error {
		ok(os.Remove(link))
		ok(os.Symlink("../../../.other.md", link))
		return file.Sync()
	})()
	_, err := storage.Replace(projectID, file.ID, revision(original), []byte("# Updated\n"))
	expect(t, err, ErrConflict)
	for _, target := range []string{".original.md", ".other.md"} {
		if got := string(must(os.ReadFile(filepath.Join(root, target)))); got != string(original) {
			t.Fatal(target, got)
		}
	}
	ok(os.Remove(link))
	ok(os.Symlink("../../../escape/source.md", link))
	if files := must(storage.Files(projectID)); len(files) != 0 {
		t.Fatal(files)
	}
	_, _, err = storage.SnapshotSources(context.Background(), projectID)
	expect(t, err, ErrNotFound)
}

func TestLinkedProjectsSerializeWritesToSharedSource(t *testing.T) {
	storage, alpha, root, config := setup(t)
	beta := must(storage.Projects())[1].ID
	source := filepath.Join(root, ".shared.md")
	original := []byte("# Original\n")
	ok(os.WriteFile(source, original, 0600))
	for _, project := range []string{"alpha", "beta"} {
		zettel := filepath.Join(root, project, "notes", "20260101000000")
		ok(os.MkdirAll(zettel, 0700))
		ok(os.Symlink("../../../.shared.md", filepath.Join(zettel, "README.md")))
	}
	other := must(Open(config))
	defer other.Close()
	otherBeta := must(other.Projects())[1].ID
	first := must(storage.Files(alpha))[0]
	second := must(other.Files(otherBeta))[0]
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, update := range []struct {
		storage *Store
		project string
		file    File
		body    string
	}{
		{storage, alpha, first, "# First\n"},
		{other, otherBeta, second, "# Second\n"},
	} {
		go func() {
			<-start
			_, err := update.storage.Replace(update.project, update.file.ID, revision(original), []byte(update.body))
			results <- err
		}()
	}
	close(start)
	counts := map[error]int{<-results: 1}
	counts[<-results]++
	if counts[nil] != 1 || counts[ErrConflict] != 1 {
		t.Fatal(counts)
	}
	if files := must(storage.Files(beta)); len(files) != 1 || files[0].Title == "Original" {
		t.Fatal(files)
	}
}

func TestWatchLinkedSource(t *testing.T) {
	storage, projectID, root, _ := setup(t)
	zettel := filepath.Join(root, "alpha", "notes", "20260101000000")
	ok(os.MkdirAll(zettel, 0700))
	backing := filepath.Join(root, ".backing.md")
	ok(os.WriteFile(backing, []byte("# Before\n"), 0600))
	ok(os.Symlink("../../../.backing.md", filepath.Join(zettel, "README.md")))
	hints, stop := storage.Changes()
	defer stop()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- storage.Watch(ctx) }()
	defer func() { cancel(); expect(t, <-done, nil) }()
	changed(t, hints)
	ok(os.WriteFile(backing, []byte("# After\n"), 0600))
	changed(t, hints)
	if files := must(storage.Files(projectID)); len(files) != 1 || files[0].Title != "After" {
		t.Fatal(files)
	}
}
