package main

import (
	"bytes"

	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type watcher struct {
	taskCLI
	log     *os.File
	timeout time.Duration
}

func lockWatch(path string) bool {
	if err := os.Mkdir(path, 0777); err != nil {
		if !os.IsExist(err) {
			return false
		}
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() {
			return false
		}
		data, _ := os.ReadFile(filepath.Join(path, "pid"))
		holder := strings.TrimSpace(string(data))
		if holder == "" {
			if time.Since(info.ModTime()) < 2*time.Minute {
				return false
			}
		} else if pid, err := strconv.Atoi(holder); err == nil && pid > 0 && syscall.Kill(pid, 0) == nil {
			return false
		}
		unlockWatch(path)
		if os.Mkdir(path, 0777) != nil {
			return false
		}
	}
	if os.WriteFile(filepath.Join(path, "pid"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0666) != nil {
		unlockWatch(path)
		return false
	}
	return true
}

func unlockWatch(path string) {
	_ = syscall.Unlink(filepath.Join(path, "pid"))
	_ = syscall.Rmdir(path)
}

func watchTimeout() time.Duration {
	raw := os.Getenv("WATCH_TIMEOUT")
	if raw == "0" {
		return 0
	}
	seconds, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || seconds == 0 || seconds > math.MaxInt64/uint64(time.Second) {
		return time.Minute
	}
	return time.Duration(seconds) * time.Second
}

func (c taskCLI) tick(_ []string) int {
	root, err := filepath.Abs(c.root)
	if err != nil {
		return c.fail(1, "%v", err)
	}
	c.root = root
	commonDir, err := filepath.Abs(envOr("WATCH_COMMON_DIR", filepath.Join(c.scripts, "watch.common.d")))
	if err != nil {
		return c.fail(1, "%v", err)
	}
	if !isDir(c.root) {
		return 0
	}
	if _, err := os.Stat(filepath.Join(c.root, ".watch-disabled")); err == nil {
		return 0
	}
	// Serialize stale lock recovery while keeping the PID directory for older watchers.
	guard, err := os.Open(c.root)
	if err != nil {
		return c.fail(1, "%v", err)
	}
	defer func() { _ = guard.Close() }()
	if err := syscall.Flock(int(guard.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return 0
		}
		return c.fail(1, "%v", err)
	}
	lock := filepath.Join(c.root, ".watch.lock")
	if !lockWatch(lock) {
		return 0
	}
	defer unlockWatch(lock)
	logPath := filepath.Join(c.root, ".watch.log")
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		return c.fail(1, "%v", err)
	}
	defer func() { _ = log.Close() }()
	w := watcher{c, log, watchTimeout()}
	restore := filepath.Join(c.scripts, "actions-restore.py")
	if executable(restore) {
		if _, rc := w.runCheck(exec.Command(restore, "check")); rc != 0 {
			w.logLine("ACTIONS pane check unavailable")
		}
	}
	common := checks(commonDir)
	entries, _ := os.ReadDir(c.root)
	for _, e := range entries {
		task := e.Name()
		dir := filepath.Join(c.root, task)
		if strings.HasPrefix(task, ".") || strings.HasPrefix(task, "_") || !isDir(dir) {
			continue
		}
		w.runTask(task, dir, common)
	}
	if maxLines, err := strconv.Atoi(envOr("WATCH_LOG_MAX_LINES", "500")); err == nil && maxLines >= 0 {
		if err := capLog(log, maxLines); err != nil {
			fmt.Fprintln(c.err, err)
		}
	}
	if err := os.WriteFile(filepath.Join(c.root, ".watch-last"), []byte(time.Now().Format(time.DateTime)+"\n"), 0666); err != nil {
		fmt.Fprintln(c.err, err)
	}
	archive := filepath.Join(c.scripts, "archive-candidates.sh")
	if executable(archive) {
		if out, rc := w.runCheck(exec.Command(archive)); rc == 0 && out != "" {
			if err := c.inbox("watch", flatten.Replace(out)); err != nil {
				return c.fail(1, "%v", err)
			}
		}
	}
	return 0
}

func executable(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular() && st.Mode()&0111 != 0
}

func capLog(log *os.File, n int) error {
	b, err := os.ReadFile(log.Name())
	if err != nil {
		return err
	}
	if bytes.Count(b, []byte("\n")) <= n {
		return nil
	}
	lines := bytes.SplitAfter(b, []byte("\n"))
	if len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	if err := log.Truncate(0); err != nil {
		return err
	}
	_, err = log.Write(bytes.Join(lines[len(lines)-n:], nil))
	return err
}

func (w watcher) logLine(s string) {
	fmt.Fprintln(w.log, time.Now().Format(time.DateTime), s)
}

func checks(dir string) []string {
	var paths []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") || !strings.HasSuffix(e.Name(), ".sh") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
			paths = append(paths, path)
		}
	}
	return paths
}

var spaces = regexp.MustCompile(" +")

func (w watcher) runTask(task, dir string, common []string) {
	var labels, outputs []string
	local := checks(filepath.Join(dir, "watch.d"))
	for i, path := range slices.Concat(common, local) {
		label := filepath.Base(path)
		state := filepath.Join(dir, "watch.state")
		if i < len(common) {
			label = "common/" + label
			state = filepath.Join(state, "common")
		}
		if err := os.MkdirAll(state, 0777); err != nil {
			fmt.Fprintln(w.log, err)
			w.logLine(task + "/" + label + " skipped: cannot create " + state)
			continue
		}
		cmd := exec.Command("bash", path)
		cmd.Dir = dir
		cmd.Env = append(cmd.Environ(), "HERDR_TASK="+task, "HERDR_TASK_DIR="+dir, "WATCH_STATE_DIR="+state)
		out, rc := w.runCheck(cmd)
		if rc != 0 {
			w.logLine(fmt.Sprintf("%s/%s exited %d", task, label, rc))
			continue
		}
		if out == "" {
			continue
		}
		labels = append(labels, strings.TrimSuffix(label, ".sh"))
		outputs = append(outputs, strings.TrimRight(spaces.ReplaceAllString(flatten.Replace(out), " "), " "))
	}
	if len(outputs) > 1 {
		for i := range outputs {
			outputs[i] = labels[i] + ": " + outputs[i]
		}
	}
	msg := strings.Join(outputs, " | ")
	if msg == "" {
		return
	}
	if chars := []rune(msg); len(chars) > 2000 {
		msg = string(chars[:2000]) + "... (truncated)"
	}
	msg = "[watch] " + msg
	ask := envOr("WATCH_TASK_ASK", filepath.Join(w.scripts, "task-ask.sh"))
	if timedRun(exec.Command(ask, task, msg, "--no-wait"), 180*time.Second) != 0 {
		if err := w.inbox(task, msg); err != nil {
			fmt.Fprintln(w.err, err)
		}
	}
}

func (w watcher) runCheck(cmd *exec.Cmd) (string, int) {
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, w.log
	rc := timedRun(cmd, w.timeout)
	return strings.TrimRight(out.String(), "\n"), rc
}

func timedRun(cmd *exec.Cmd, timeout time.Duration) int {
	cmd.WaitDelay = timeout
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Env = append(cmd.Environ(), "LC_ALL="+envOr("LC_ALL", "en_US.UTF-8"))
	if err := cmd.Start(); err != nil {
		if cmd.Stderr != nil {
			fmt.Fprintln(cmd.Stderr, err)
		}
		return 127
	}
	done := make(chan int, 1)
	go func() { done <- exitStatus(cmd.Wait()) }()
	var deadline <-chan time.Time
	if timeout > 0 {
		deadline = time.After(timeout)
	}
	select {
	case rc := <-done:
		return rc
	case <-deadline:
		pgid := -cmd.Process.Pid
		_ = syscall.Kill(pgid, syscall.SIGTERM)
		time.Sleep(200 * time.Millisecond)
		_ = syscall.Kill(pgid, syscall.SIGKILL)
		<-done
		return 124
	}
}
