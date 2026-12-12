package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

const taskMD = "# t\n" +
	"created: 2026-11-27\n" +
	"\n" +
	"## Repos\n" +
	"- `bqls#671`: /src/bqls\n" +
	"- `other`: /src/other\n" +
	"\n" +
	"## Done\n"

func TestTaskmd(t *testing.T) {
	t.Cleanup(func() { now = time.Now })
	now = func() time.Time { return time.Date(2026, 12, 12, 23, 0, 0, 0, time.Local) }

	tests := []struct {
		name       string
		args       []string // "FILE" is replaced with the path of a copy of taskMD
		wantCode   int
		wantStdout string
		wantStderr string
		wantFile   string // "" when the file must stay as taskMD
	}{
		{
			name:     "add-repo",
			args:     []string{"taskmd", "add-repo", "FILE", "- `new`: /src/new"},
			wantFile: strings.Replace(taskMD, "/src/other\n", "/src/other\n- `new`: /src/new\n", 1),
		},
		{
			name:     "done",
			args:     []string{"taskmd", "done", "FILE", "bqls#671"},
			wantFile: "# t\ncreated: 2026-11-27\n\n## Repos\n- `other`: /src/other\n\n## Done\n- `bqls#671`: /src/bqls\n",
		},
		{
			name: "done with an unknown label leaves the file",
			args: []string{"taskmd", "done", "FILE", "nope"},
		},
		{
			name:       "label by dir name",
			args:       []string{"taskmd", "label", "FILE", "bqls-671"},
			wantStdout: "bqls#671\n",
		},
		{
			name:       "label falls back to the name",
			args:       []string{"taskmd", "label", "FILE", "nope"},
			wantStdout: "nope\n",
		},
		{
			name:       "label without TASK.md falls back to the name",
			args:       []string{"taskmd", "label", "MISSING", "bqls-671"},
			wantStdout: "bqls-671\n",
		},
		{
			name:       "dir-name",
			args:       []string{"taskmd", "dir-name", "bqls#671"},
			wantStdout: "bqls-671\n",
		},
		{
			name:     "close defaults to today",
			args:     []string{"taskmd", "close", "FILE"},
			wantFile: strings.Replace(taskMD, "created: 2026-11-27\n", "created: 2026-11-27\nclosed: 2026-12-12\n", 1),
		},
		{
			name:     "close with --date",
			args:     []string{"taskmd", "close", "--date", "2027-01-02", "FILE"},
			wantFile: strings.Replace(taskMD, "created: 2026-11-27\n", "created: 2026-11-27\nclosed: 2027-01-02\n", 1),
		},
		{
			name:       "close with a bad --date is a usage error",
			args:       []string{"taskmd", "close", "--date", "2027-1-2", "FILE"},
			wantCode:   2,
			wantStderr: "2027-1-2",
		},
		{
			name:       "add-repo on a missing file fails",
			args:       []string{"taskmd", "add-repo", "MISSING", "- `new`: /src/new"},
			wantCode:   1,
			wantStderr: "TASK.md",
		},
		{
			name:       "done on a missing file fails",
			args:       []string{"taskmd", "done", "MISSING", "a"},
			wantCode:   1,
			wantStderr: "TASK.md",
		},
		{
			name:       "close on a missing file fails",
			args:       []string{"taskmd", "close", "MISSING"},
			wantCode:   1,
			wantStderr: "TASK.md",
		},
		{
			name:       "add-repo needs two arguments",
			args:       []string{"taskmd", "add-repo", "FILE"},
			wantCode:   2,
			wantStderr: "Usage: htask taskmd add-repo <TASK.md> <line>",
		},
		{
			name:       "done needs two arguments",
			args:       []string{"taskmd", "done", "FILE", "a", "b"},
			wantCode:   2,
			wantStderr: "Usage: htask taskmd done <TASK.md> <label>",
		},
		{
			name:       "label needs two arguments",
			args:       []string{"taskmd", "label", "FILE"},
			wantCode:   2,
			wantStderr: "Usage: htask taskmd label <TASK.md> <name>",
		},
		{
			name:       "dir-name needs one argument",
			args:       []string{"taskmd", "dir-name"},
			wantCode:   2,
			wantStderr: "Usage: htask taskmd dir-name <label>",
		},
		{
			name:       "close takes --date before the file",
			args:       []string{"taskmd", "close", "FILE", "--date", "2027-01-02"},
			wantCode:   2,
			wantStderr: "Usage: htask taskmd close [--date YYYY-MM-DD] <TASK.md>",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "TASK.md")
			if err := os.WriteFile(file, []byte(taskMD), 0o640); err != nil {
				t.Fatal(err)
			}
			args := make([]string, len(tt.args))
			for i, a := range tt.args {
				switch a {
				case "FILE":
					a = file
				case "MISSING":
					a = filepath.Join(dir, "missing", "TASK.md")
				}
				args[i] = a
			}

			var stdout, stderr bytes.Buffer
			if got := run(args, &stdout, &stderr); got != tt.wantCode {
				t.Errorf("exit code = %d, want %d (stderr: %q)", got, tt.wantCode, stderr.String())
			}
			if diff := cmp.Diff(tt.wantStdout, stdout.String()); diff != "" {
				t.Errorf("stdout mismatch (-want +got):\n%s", diff)
			}
			if tt.wantStderr == "" && stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			} else if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantStderr)
			}

			wantFile := tt.wantFile
			if wantFile == "" {
				wantFile = taskMD
			}
			if diff := cmp.Diff(wantFile, readFile(t, file)); diff != "" {
				t.Errorf("TASK.md mismatch (-want +got):\n%s", diff)
			}
			info, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != 0o640 {
				t.Errorf("TASK.md mode = %v, want 0640", got)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 {
				t.Errorf("files left in the directory: %v", entries)
			}
		})
	}
}

func TestTaskmdEditKeepsSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.md")
	if err := os.WriteFile(target, []byte(taskMD), 0o640); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "TASK.md")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if got := run([]string{"taskmd", "done", link, "bqls#671"}, &stdout, &stderr); got != exitOK {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", got, stderr.String())
	}
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("TASK.md is no longer a symlink: mode %v", info.Mode())
	}
	want := "# t\ncreated: 2026-11-27\n\n## Repos\n- `other`: /src/other\n\n## Done\n- `bqls#671`: /src/bqls\n"
	if diff := cmp.Diff(want, readFile(t, target)); diff != "" {
		t.Errorf("target mismatch (-want +got):\n%s", diff)
	}
}

func TestTaskmdUnchangedFileIsNotRewritten(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "TASK.md")
	if err := os.WriteFile(file, []byte(taskMD), 0o640); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if got := run([]string{"taskmd", "done", file, "nope"}, &stdout, &stderr); got != exitOK {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", got, stderr.String())
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Errorf("TASK.md was rewritten: mtime %v, want %v", info.ModTime(), old)
	}
}

func TestTaskmdLabelReportsUnreadableFile(t *testing.T) {
	// A directory cannot be read as a file, an error other than "not exist".
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	if got := run([]string{"taskmd", "label", dir, "bqls-671"}, &stdout, &stderr); got != exitFail {
		t.Errorf("exit code = %d, want %d", got, exitFail)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "htask taskmd label") {
		t.Errorf("stderr = %q, want it to name the command", stderr.String())
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
