package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/kitagry/htask/internal/herdr"
)

var taskName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
var orgDialog = regexp.MustCompile(`(?im)^[^\pL\pN]*This session belongs to another organization`)

func (c taskCLI) taskFor(label string) string {
	if taskName.MatchString(label) && isDir(filepath.Join(c.root, label)) {
		return label
	}
	return ""
}

func (c taskCLI) noteLocation() (string, string) {
	ctx := context.Background()
	cli := herdr.CLI{}
	ws, pane, task := os.Getenv("HERDR_WORKSPACE_ID"), os.Getenv("HERDR_PANE_ID"), os.Getenv("HERDR_TASK")
	if task == "" && ws != "" {
		workspaces, _ := cli.Workspaces(ctx)
		for _, w := range workspaces {
			if w.ID == ws {
				task = c.taskFor(w.Label)
				if task == "" && w.Label == "master" {
					return "master", "master"
				}
				break
			}
		}
	}
	if task == "" {
		task = "none"
	} else if ws != "" && pane != "" {
		panes, _ := cli.Panes(ctx, ws)
		tabs, _ := cli.Tabs(ctx, ws)
		if label := tabLabel(panes, tabs, pane); label != "" {
			return task, label
		}
	}
	cwd, _ := os.Getwd()
	return task, filepath.Base(cwd)
}

func tabLabel(panes []herdr.Pane, tabs []herdr.Tab, id string) string {
	for _, p := range panes {
		if p.ID == id && p.Tab != "" {
			for _, tab := range tabs {
				if tab.ID == p.Tab {
					return tab.Label
				}
			}
		}
	}
	return ""
}

func coordinator(panes []herdr.Pane, tabs []herdr.Tab) string {
	var fallback string
	for _, tab := range tabs {
		if tab.Label != "task" || tab.ID == "" {
			continue
		}
		for _, p := range panes {
			if p.Tab != tab.ID || p.Label == "ACTIONS" {
				continue
			}
			if p.Agent != nil {
				return p.ID
			}
			if fallback == "" {
				fallback = p.ID
			}
		}
		break
	}
	return fallback
}

func liveAgent(agents []herdr.Agent, thread string) (herdr.Agent, bool) {
	var live herdr.Agent
	n := 0
	for _, a := range agents {
		if a.Name == "codex" && a.Session.Value == thread {
			live = a
			n++
		}
	}
	return live, n == 1 && live.Pane != "" && live.Workspace != ""
}

func (c taskCLI) report(args []string) int {
	if len(args) == 0 {
		return c.fail(2, "usage: %s/task-report.sh <message>", c.scripts)
	}
	ctx := context.Background()
	cli := herdr.CLI{}
	ws, pane, task := os.Getenv("HERDR_WORKSPACE_ID"), os.Getenv("HERDR_PANE_ID"), os.Getenv("HERDR_TASK")
	thread := os.Getenv("CODEX_THREAD_ID")
	var cwd string
	if thread != "" {
		agents, err := cli.Agents(ctx)
		live, ok := liveAgent(agents, thread)
		if err != nil || !ok {
			return c.fail(1, "NOT SENT: could not identify a unique live Codex pane for this thread")
		}
		ws, pane, cwd, task = live.Workspace, live.Pane, live.CWD, ""
	}
	if pane == "" {
		return c.fail(1, "HERDR_PANE_ID: not inside a herdr pane")
	}
	workspaces, err := cli.Workspaces(ctx)
	if err != nil {
		return c.fail(1, "%v", err)
	}
	for _, w := range workspaces {
		if w.ID == ws && ws != "" {
			if task == "" {
				task = c.taskFor(w.Label)
			}
			if task != w.Label {
				task = ""
			}
			break
		}
	}
	if task == "" {
		return c.fail(1, "ERROR: not inside a task pane (HERDR_TASK is unset and the workspace is not a task)")
	}
	targetWS := ""
	for _, w := range workspaces {
		if w.Label == task && (ws == "" || ws == w.ID) {
			targetWS = w.ID
			break
		}
	}
	if targetWS == "" {
		return c.fail(1, "ERROR: no agent to report to (pane '?')")
	}
	tabs, err := cli.Tabs(ctx, targetWS)
	if err != nil {
		return c.fail(1, "%v", err)
	}
	panes, err := cli.Panes(ctx, targetWS)
	if err != nil {
		return c.fail(1, "%v", err)
	}
	target := coordinator(panes, tabs)
	if target == "" {
		return c.fail(1, "ERROR: no agent to report to (pane '?')")
	}
	if pane == target {
		if thread != "" {
			a, e1 := os.Stat(cwd)
			b, e2 := os.Stat(filepath.Join(c.root, task))
			if e1 != nil || e2 != nil || !os.SameFile(a, b) {
				return c.fail(1, "NOT SENT: coordinator directory does not match workspace %s", task)
			}
		}
		if err := c.inbox(task, strings.ReplaceAll(args[0], "\n", " ")); err != nil {
			return c.fail(1, "%v", err)
		}
		fmt.Fprintln(c.err, "承認済みの範囲は返答を待たず次工程へ。判断が要る部分だけ止め、master への相談は冒頭に [consult]。")
		return 0
	}
	from := tabLabel(panes, tabs, pane)
	if from == "" {
		return c.fail(1, "NOT SENT: could not identify source tab")
	}
	agents, err := cli.Agents(ctx)
	if err != nil {
		return c.fail(1, "%v", err)
	}
	for _, a := range agents {
		if a.Pane == target {
			return c.deliver(task, target, a.Status, "["+from+"] "+args[0])
		}
	}
	return c.fail(1, "ERROR: no agent to report to (pane '%s')", target)
}

func (c taskCLI) inbox(task, message string) error {
	return appendLine(filepath.Join(c.root, ".inbox"), time.Now().Format(time.DateTime)+"\t"+task+"\t"+message, false)
}

func (c taskCLI) deliver(task, target, status, message string) int {
	switch status {
	case "blocked":
		return c.fail(4, "NOT SENT: %s is blocked on a prompt; retry on the next check", target)
	case "working":
		screen, err := exec.Command("herdr", "pane", "read", target, "--source", "visible").Output()
		if err != nil || !orgDialog.Match(screen) {
			cmd := exec.Command("herdr", "agent", "prompt", target, message)
			cmd.Stderr = c.err
			return c.execute(cmd)
		}
	default:
		cmd := exec.Command(filepath.Join(c.scripts, "send-instruction.sh"), target, message)
		cmd.Stdout, cmd.Stderr = c.out, c.err
		if code := c.execute(cmd); code != 5 {
			return code
		}
	}
	if err := c.inbox(task, strings.ReplaceAll(message, "\n", " ")); err != nil {
		return c.fail(1, "%v", err)
	}
	fmt.Fprintf(c.err, "NOTE: the coordinator's tab shows an organization dialog; the report went to %s/.inbox\n", c.root)
	return 0
}

func (c taskCLI) execute(cmd *exec.Cmd) int {
	if err := cmd.Run(); err != nil {
		if cmd.ProcessState != nil {
			return exitStatus(err)
		}
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, exec.ErrNotFound) {
			return c.fail(127, "%v", err)
		}
		return c.fail(126, "%v", err)
	}
	return 0
}

func exitStatus(err error) int {
	if err == nil {
		return 0
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return 1
	}
	if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return exit.ExitCode()
}
