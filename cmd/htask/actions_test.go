package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestActionsLint(t *testing.T) {
	dir := t.TempDir()
	clean := writeFile(t, dir, "clean.md", "- **🟠 1 [htask#1](https://github.com/kitagry/htask/pull/1) を merge してよい?**\n")
	dirty := writeFile(t, dir, "dirty.md", "- **🟠 1 PR #42 を merge してよい?**\n  - #7 と gokart#715\n")
	noID := writeFile(t, dir, "noid.md", "- **🟢 Check PR #3**\n- **✅ done without ID**\n- **🟠 2 fine**\n- **⏳ wait for it**\n- **🟠 merge it?** → ✅ 済み\n")

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:     "no violations",
			args:     []string{"actions", "lint", clean},
			wantCode: 0,
		},
		{
			name:     "one line per violation across files",
			args:     []string{"actions", "lint", clean, dirty},
			wantCode: 1,
			wantStdout: dirty + ":1: PR #42 is not a link\n" +
				dirty + ":2: #7 is not a link\n" +
				dirty + ":2: gokart#715 is not a link\n",
		},
		{
			name:     "json output",
			args:     []string{"actions", "lint", "--json", dirty},
			wantCode: 1,
			wantStdout: `[{"file":"` + dirty + `","line":1,"col":12,"kind":"ref","ref":"PR #42"},` +
				`{"file":"` + dirty + `","line":2,"col":5,"kind":"ref","ref":"#7"},` +
				`{"file":"` + dirty + `","line":2,"col":12,"kind":"ref","ref":"gokart#715"}]` + "\n",
		},
		{
			// Done items need no answer, so they may go without an ID, also when
			// "→ ✅" is appended to an item that is otherwise left as it was.
			name:     "open items without an ID",
			args:     []string{"actions", "lint", noID},
			wantCode: 1,
			wantStdout: noID + ":1: item has no ID\n" +
				noID + ":1: PR #3 is not a link\n" +
				noID + ":4: item has no ID\n",
		},
		{
			name:     "json output for an item without an ID",
			args:     []string{"actions", "lint", "--json", noID},
			wantCode: 1,
			wantStdout: `[{"file":"` + noID + `","line":1,"col":1,"kind":"no-id"},` +
				`{"file":"` + noID + `","line":1,"col":16,"kind":"ref","ref":"PR #3"},` +
				`{"file":"` + noID + `","line":4,"col":1,"kind":"no-id"}]` + "\n",
		},
		{
			name:       "json output without violations is an empty array",
			args:       []string{"actions", "lint", "--json", clean},
			wantCode:   0,
			wantStdout: "[]\n",
		},
		{
			name:       "no files is a usage error",
			args:       []string{"actions", "lint"},
			wantCode:   2,
			wantStderr: "Usage: htask actions lint",
		},
		{
			name:       "unknown flag is a usage error",
			args:       []string{"actions", "lint", "--nope", clean},
			wantCode:   2,
			wantStderr: "flag provided but not defined",
		},
		{
			name:       "unreadable file is a usage error",
			args:       []string{"actions", "lint", filepath.Join(dir, "missing.md")},
			wantCode:   2,
			wantStderr: "missing.md",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			got := run(tt.args, &stdout, &stderr)
			if got != tt.wantCode {
				t.Errorf("exit code = %d, want %d (stderr: %q)", got, tt.wantCode, stderr.String())
			}
			if diff := cmp.Diff(tt.wantStdout, stdout.String()); diff != "" {
				t.Errorf("stdout mismatch (-want +got):\n%s", diff)
			}
			// strings.Contains always holds for an empty want, so check emptiness explicitly.
			if tt.wantStderr == "" && stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			} else if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

// stubHerdr puts a herdr on PATH that answers "workspace list" with the
// given JSON and logs every call.
func stubHerdr(t *testing.T, listJSON string, exitCode int) (log string) {
	t.Helper()
	dir := t.TempDir()
	log = filepath.Join(dir, "calls")
	script := "#!/bin/sh\n" +
		"echo \"$*\" >> '" + log + "'\n" +
		"if [ \"$1 $2\" = \"workspace list\" ]; then echo '" + listJSON + "'; fi\n" +
		"exit " + strconv.Itoa(exitCode) + "\n"
	writeFile(t, dir, "herdr", script)
	if err := os.Chmod(filepath.Join(dir, "herdr"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

func TestActionsBuild(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "alpha"), "ACTIONS.md", "- **🟠 1 question**\n")
	t.Setenv("HERDR_TASKS_ROOT", root)
	t.Setenv("HERDR_BOARD_URL", "http://env.example/docs")
	t.Setenv("MASTER_WORKSPACE", "boss")
	log := stubHerdr(t, `{"result":{"workspaces":[{"workspace_id":"w1","label":"boss"},{"workspace_id":"w2","label":"alpha"}]}}`, 0)

	var stdout, stderr bytes.Buffer
	if code := run([]string{"actions", "build", "--board-url", "http://flag.example/docs"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr.String())
	}
	compact, err := os.ReadFile(filepath.Join(root, "ACTIONS.compact.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(compact), "[alpha#1](http://flag.example/docs/alpha/ACTIONS.md)") {
		t.Errorf("compact does not link to the --board-url:\n%s", compact)
	}
	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	want := "workspace list\n" +
		"workspace report-metadata w1 --source master-actions --token actions=要対応 🟠1\n" +
		"workspace report-metadata w2 --source master-actions --token actions=要対応 🟠1\n"
	if diff := cmp.Diff(want, string(calls)); diff != "" {
		t.Errorf("herdr calls mismatch (-want +got):\n%s", diff)
	}
}

func TestActionsBuildBoardURLFromEnv(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, ".master-actions.md", "- **🟢 M1 x**\n")
	t.Setenv("HERDR_TASKS_ROOT", root)
	t.Setenv("HERDR_BOARD_URL", "http://env.example/docs")
	stubHerdr(t, `{"result":{"workspaces":[]}}`, 0)

	var stdout, stderr bytes.Buffer
	if code := run([]string{"actions", "build"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d, stderr: %s", code, stderr.String())
	}
	compact, err := os.ReadFile(filepath.Join(root, "ACTIONS.compact.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(compact), "全体の詳細: http://env.example/docs/ACTIONS.md") {
		t.Errorf("compact does not use HERDR_BOARD_URL:\n%s", compact)
	}
}

func TestActionsBuildErrors(t *testing.T) {
	t.Run("arguments are a usage error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"actions", "build", "extra"}, &stdout, &stderr); code != 2 {
			t.Errorf("exit code = %d, want 2", code)
		}
	})
	t.Run("a herdr failure fails after the files are written", func(t *testing.T) {
		root := t.TempDir()
		t.Setenv("HERDR_TASKS_ROOT", root)
		stubHerdr(t, ``, 1)
		var stdout, stderr bytes.Buffer
		if code := run([]string{"actions", "build"}, &stdout, &stderr); code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
		if _, err := os.Stat(filepath.Join(root, "ACTIONS.md")); err != nil {
			t.Errorf("ACTIONS.md was not written: %v", err)
		}
		if !strings.Contains(stderr.String(), "herdr") {
			t.Errorf("stderr = %q, want the herdr error", stderr.String())
		}
	})
}
