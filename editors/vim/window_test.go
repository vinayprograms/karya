package vim_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDateWindowHighlights(t *testing.T) {
	vim, err := exec.LookPath("vim")
	if err != nil {
		t.Skip("Vim not installed")
	}
	dir := t.TempDir()
	stub := `#!/bin/sh
printf '%s\n' '{"keywords":{"TODO":{"category":"active","fg":"#aaaaaa"},"DONE":{"category":"completed","fg":"#bbbbbb"}},"elements":{"date":{"fg":"#888888"},"past-date":{"fg":"#ff2222"},"today-date":{"fg":"#eeee22"}}}'
`
	if err := os.WriteFile(filepath.Join(dir, "todo"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	script := `source plugin/karya.vim
let active='@s:1900-01-01..2999-12-31'
let past='@d:1900-01-01..1900-12-31'
call setline(1, ['TODO: work '.active."\t".past, 'DONE: complete '.active, 'TODO: email user'.past, 'TODO: bare @1900-01-01..2999-12-31'])
set filetype=markdown
let matches=getmatches()
call assert_equal(3,len(matches))
call assert_equal('karyaDeadline',matches[0].group)
call assert_equal([1,12,strlen(active)],matches[0].pos1)
call assert_equal('karyaOverdue',matches[1].group)
call assert_equal([1,13+strlen(active),strlen(past)],matches[1].pos1)
call assert_equal('karyaDeadline',matches[2].group)
call assert_equal('karyaScheduled',synIDattr(synID(1,11+strlen(active),1),'name'))
call assert_equal('karyaDue',synIDattr(synID(1,12+strlen(active)+strlen(past),1),'name'))
if !empty(v:errors) | call writefile(v:errors, $KARYA_TEST_ERRORS) | cquit | endif
qa!
`
	path := filepath.Join(dir, "check.vim")
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "errors")
	t.Setenv("KARYA_TEST_ERRORS", log)
	if output, err := exec.Command(vim, "-Nu", "NONE", "-n", "-es", "-S", path).CombinedOutput(); err != nil {
		report, _ := os.ReadFile(log)
		t.Fatalf("%v: %s %s", err, output, report)
	}
}
