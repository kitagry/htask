package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func sandbox(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	for _, key := range strings.Fields("CODEX_THREAD_ID HERDR_TASK HERDR_TASK_DIR HERDR_PANE_ID HERDR_WORKSPACE_ID WATCH_COMMON_DIR WATCH_TASK_ASK WATCH_LOG_MAX_LINES WATCH_TIMEOUT WATCH_SCHEDULER YOURTURN_REPLY_STATUS XDG_CONFIG_HOME LAUNCH_AGENTS_DIR") {
		t.Setenv(key, "")
	}
	for _, key := range strings.Fields("HOME NOTEBOOK_DIR HERDR_TASK_SCRIPTS_DIR") {
		t.Setenv(key, d)
	}
	t.Setenv("HERDR_TASKS_ROOT", d+"/tasks")
	t.Setenv("PATH", d+":"+os.Getenv("PATH"))
	for _, name := range strings.Fields("herdr launchctl systemctl systemd-analyze plutil") {
		fixture(t, d+"/"+name, `echo "$0 $*" >> "$HOME/calls"`)
	}
	return d
}

func fixture(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/usr/bin/env bash\n"+body+"\n"), 0755); err != nil {
		t.Fatal(err)
	}
}

func containsFile(t *testing.T, path, want string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), want) {
		t.Errorf("%s: %v got %q, want %q", path, err, b, want)
	}
}

func invoke(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, err bytes.Buffer
	if got := run(args, &out, &err); got != want {
		t.Fatalf("%v: got %d want %d: %s", args, got, want, err.String())
	}
	return out.String() + err.String()
}

func TestRecords(t *testing.T) {
	d := sandbox(t)
	t.Setenv("HERDR_TASK", "yes")
	invoke(t, 0, "note", "--said", " a\nb ", "--repo", "a/b", "--applied")
	files, _ := filepath.Glob(d + "/notes/*.md")
	if len(files) != 1 {
		t.Fatal(files)
	}
	containsFile(t, files[0], " a b {src: said, task: 'yes',")
	containsFile(t, files[0], "state: applied, repo: a/b}")
	invoke(t, 2, "note", "x", "--repo", "bad")
	key := "r-20000101T000000-abcd"
	invoke(t, 0, "reply-state", key, "acked")
	containsFile(t, d+"/tasks/.reply-status", key+"\tacked\t")
	invoke(t, 2, "reply-state", key+"\n", "acked")
	invoke(t, 2, "reply-state", key, "done")
	t.Setenv("HERDR_TASK_SCRIPTS_DIR", "relative")
	invoke(t, 1, "note", "oops")
}

func TestReportRouting(t *testing.T) {
	d := sandbox(t)
	fixture(t, d+"/tasks/t/TASK.md", "")
	fixture(t, d+"/herdr", `case "$1 $2" in
 "workspace list") echo '{"result":{"workspaces":[{"workspace_id":"w","label":"t"}]}}';;
 "tab list") echo '{"result":{"tabs":[{"tab_id":"a","label":"task"},{"tab_id":"b","label":"repo"}]}}';;
 "pane list") echo '{"result":{"panes":[{"pane_id":"skip","label":"ACTIONS","agent":"codex","tab_id":"a"},{"pane_id":"empty","tab_id":"a"},{"pane_id":"c","tab_id":"a","agent":"codex"},{"pane_id":"p","tab_id":"b"}]}}';;
 "agent list") printf '{"result":{"agents":[{"pane_id":"c","agent_status":"%s"},%s]}}' "$STATUS" "$LIVE";;
 "pane read") echo "$SCREEN";;
 "agent prompt") echo "$*" >> "$HOME/sent";;
 esac`)
	t.Setenv("HERDR_TASK", "other")
	t.Setenv("HERDR_PANE_ID", "c")
	t.Setenv("CODEX_THREAD_ID", "thread")
	live := `{"agent":"codex","workspace_id":"w","pane_id":"p","agent_session":{"value":"thread"}}`
	t.Setenv("STATUS", "working")
	for _, bad := range []string{"{}", live + "," + live, strings.Replace(live, `"p"`, `"c"`, 1)} {
		t.Setenv("LIVE", bad)
		invoke(t, 1, "report", "bad")
	}
	t.Setenv("LIVE", live)
	t.Setenv("STATUS", "blocked")
	invoke(t, 4, "report", "bad")
	t.Setenv("STATUS", "working")
	t.Setenv("SCREEN", "│ This session belongs to another organization")
	invoke(t, 0, "report", "one\ntwo")
	containsFile(t, d+"/tasks/.inbox", "\tt\t[repo] one two\n")
	if _, err := os.Stat(d + "/sent"); !os.IsNotExist(err) {
		t.Fatal("unexpected prompt")
	}
	t.Setenv("SCREEN", "")
	invoke(t, 0, "report", "good")
	containsFile(t, d+"/sent", "agent prompt c [repo] good")
	t.Setenv("STATUS", "idle")
	fixture(t, d+"/send-instruction.sh", "exit 5")
	invoke(t, 0, "report", "fallback")
	containsFile(t, d+"/tasks/.inbox", "[repo] fallback")
}

func TestWatchTick(t *testing.T) {
	d := sandbox(t)
	t.Setenv("WATCH_TIMEOUT", "1")
	fixture(t, d+"/watch.common.d/x.sh", `echo "$HERDR_TASK"; touch "$WATCH_STATE_DIR/ran"`)
	fixture(t, d+"/tasks/t/watch.d/x.sh", `echo -e "a\t b"`)
	fixture(t, d+"/tasks/t/watch.d/hang.sh", `(trap '' TERM; sleep 2; touch "$HOME/leak") & wait`)
	fixture(t, d+"/task-ask.sh", `echo "$*" >> "$HOME/calls"; exit 1`)
	fixture(t, d+"/archive-candidates.sh", "echo archive")
	fixture(t, d+"/actions-restore.py", "exit 1")
	invoke(t, 0, "watch", "tick")
	containsFile(t, d+"/tasks/.watch.log", "t/hang.sh exited 124")
	containsFile(t, d+"/tasks/.watch.log", "ACTIONS pane check unavailable")
	containsFile(t, d+"/calls", "t [watch] common/x: t | x: a b --no-wait")
	containsFile(t, d+"/tasks/.inbox", "\twatch\tarchive")
	containsFile(t, d+"/tasks/t/watch.state/common/ran", "")
}

func TestSchedulers(t *testing.T) {
	d := sandbox(t)
	for _, s := range []string{"systemd", "launchd"} {
		t.Setenv("WATCH_SCHEDULER", s)
		invoke(t, 0, "watch", "install")
		path := d + "/.config/systemd/user/herdr-task-watch.service"
		if s == "launchd" {
			path = d + "/Library/LaunchAgents/com.herdr-task.watch.plist"
		}
		containsFile(t, path, d+"/watch-tick.sh")
		invoke(t, 0, "watch", "uninstall")
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal(path)
		}
	}
	containsFile(t, d+"/calls", "systemctl --user restart herdr-task-watch.timer")
	containsFile(t, d+"/calls", "launchctl bootstrap gui/")
}

func TestWatchLockSymlink(t *testing.T) {
	d := sandbox(t)
	fixture(t, d+"/other/pid", "unrelated")
	if err := os.Mkdir(d+"/tasks", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(d+"/other", d+"/tasks/.watch.lock"); err != nil {
		t.Fatal(err)
	}
	invoke(t, 0, "watch", "tick")
	containsFile(t, d+"/other/pid", "unrelated")
}

func TestWatchDefaults(t *testing.T) {
	d := sandbox(t)
	t.Setenv("HERDR_TASK_SCRIPTS_DIR", "")
	dir := d + "/.claude/skills/herdr-task/scripts"
	fixture(t, dir+"/watch.common.d/test.sh", "echo "+strings.Repeat("猫", 2001))
	fixture(t, dir+"/task-ask.sh", `echo "$2" > "$HOME/msg"`)
	fixture(t, d+"/tasks/t/TASK.md", "")
	invoke(t, 0, "watch", "tick")
	containsFile(t, d+"/msg", "[watch] "+strings.Repeat("猫", 2000)+"... (truncated)\n")
	if got := invoke(t, 2, "report"); got != "usage: "+dir+"/task-report.sh <message>\n" {
		t.Fatal(got)
	}
}

func TestUninstallKeepsDirectories(t *testing.T) {
	d := sandbox(t)
	t.Setenv("WATCH_SCHEDULER", "systemd")
	base := d + "/.config/systemd/user/herdr-task-watch"
	if err := os.MkdirAll(base+".timer", 0755); err != nil {
		t.Fatal(err)
	}
	fixture(t, d+"/target", "keep")
	if err := os.Symlink(d+"/target", base+".service"); err != nil {
		t.Fatal(err)
	}
	invoke(t, 0, "watch", "uninstall")
	if _, err := os.Stat(base + ".timer"); err != nil {
		t.Error(err)
	}
	if _, err := os.Lstat(base + ".service"); !os.IsNotExist(err) {
		t.Error("symlink was not removed")
	}
	containsFile(t, d+"/target", "keep")
}

func TestUninstallRejectsArguments(t *testing.T) {
	d := sandbox(t)
	t.Setenv("WATCH_SCHEDULER", "launchd")
	path := d + "/Library/LaunchAgents/com.herdr-task.watch.plist"
	fixture(t, path, "keep")
	for _, arg := range []string{"--help", "--dry-run", "", "extra"} {
		if got := invoke(t, 2, "watch", "uninstall", arg); got != "usage: "+d+"/uninstall-watch.sh\n" {
			t.Fatal(got)
		}
	}
	containsFile(t, path, "keep")
	if _, err := os.Stat(d + "/calls"); !os.IsNotExist(err) {
		t.Fatal("scheduler invoked")
	}
}

func TestWatchRelativePaths(t *testing.T) {
	d := sandbox(t)
	t.Chdir(d)
	t.Setenv("HERDR_TASKS_ROOT", "tasks")
	t.Setenv("WATCH_COMMON_DIR", "common")
	fixture(t, d+"/common/c.sh", `echo "$WATCH_STATE_DIR"`)
	fixture(t, d+"/tasks/t/watch.d/t.sh", `echo "$HERDR_TASK_DIR"`)
	fixture(t, d+"/task-ask.sh", `echo "$2" > "$HOME/msg"`)
	invoke(t, 0, "watch", "tick")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	containsFile(t, d+"/msg", "[watch] common/c: "+cwd+"/tasks/t/watch.state/common | t: "+cwd+"/tasks/t")
}

func TestWatchLockRecovery(t *testing.T) {
	d := sandbox(t)
	root := d + "/tasks"
	fixture(t, root+"/.watch.lock/pid", "stale")
	f, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	invoke(t, 0, "watch", "tick")
	containsFile(t, root+"/.watch.lock/pid", "stale")
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	invoke(t, 0, "watch", "tick")
	containsFile(t, root+"/.watch-last", "")
}

func TestWatchTimeout(t *testing.T) {
	for input, seconds := range map[string]int{"": 60, "0": 0, "1": 1, "120": 120, "60s": 60, "-1": 60, "-0": 60, "9223372037": 60, "18446744073709551616": 60} {
		t.Setenv("WATCH_TIMEOUT", input)
		if got := watchTimeout(); got != time.Duration(seconds)*time.Second {
			t.Errorf("%q: got %s want %ds", input, got, seconds)
		}
	}
}

func TestWatchHonorsLivePID(t *testing.T) {
	d := sandbox(t)
	lock := d + "/tasks/.watch.lock"
	if err := os.MkdirAll(lock, 0755); err != nil {
		t.Fatal(err)
	}
	pid := strconv.Itoa(os.Getpid())
	if err := os.WriteFile(lock+"/pid", []byte(pid+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	invoke(t, 0, "watch", "tick")
	containsFile(t, lock+"/pid", pid)
	if _, err := os.Stat(d + "/tasks/.watch-last"); !os.IsNotExist(err) {
		t.Fatal("tick ran despite live lock")
	}
}
