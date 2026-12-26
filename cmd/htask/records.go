package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

type taskCLI struct {
	root, scripts string
	out, err      io.Writer
}

func taskCommand(name, summary string, fn func(taskCLI, []string) int) command {
	return command{name: name, summary: summary, run: func(args []string, out, stderr io.Writer) int {
		root, err := tasksRoot()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return exitFail
		}
		scripts := envOr("HERDR_TASK_SCRIPTS_DIR", filepath.Join(os.Getenv("HOME"), ".claude/skills/herdr-task/scripts"))
		if !filepath.IsAbs(scripts) {
			fmt.Fprintln(stderr, "ERROR: HERDR_TASK_SCRIPTS_DIR must be absolute")
			return exitFail
		}
		return fn(taskCLI{root, scripts, out, stderr}, args)
	}}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func (c taskCLI) fail(code int, format string, args ...any) int {
	fmt.Fprintf(c.err, format+"\n", args...)
	return code
}

func appendLine(path, line string, lock bool) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0666)
	if err != nil {
		return err
	}

	if lock {
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
			_ = f.Close()
			return err
		}
	}
	if _, err = io.WriteString(f, line+"\n"); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func (c taskCLI) record(path, line string, lock bool) int {
	if err := os.MkdirAll(filepath.Dir(path), 0777); err != nil {
		return c.fail(1, "%v", err)
	}
	if err := appendLine(path, line, lock); err != nil {
		return c.fail(1, "%v", err)
	}
	return 0
}

var replyKey = regexp.MustCompile(`^r-[0-9]{8}T[0-9]{6}-[0-9a-f]{4}$`)

func (c taskCLI) replyState(args []string) int {
	if len(args) != 2 || !replyKey.MatchString(args[0]) || (args[1] != "relayed" && args[1] != "acked") {
		return c.fail(2, "usage: %s/reply-state.sh <key> <relayed|acked>  (key: r-YYYYMMDDTHHMMSS-xxxx)", c.scripts)
	}
	path := envOr("YOURTURN_REPLY_STATUS", filepath.Join(c.root, ".reply-status"))
	return c.record(path, args[0]+"\t"+args[1]+"\t"+time.Now().UTC().Format(time.RFC3339), false)
}

var (
	plainYAML = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9._/-]*$`)
	repoName  = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)
	flatten   = strings.NewReplacer("\n", " ", "\r", " ", "\t", " ")
)

func yamlValue(s string) string {
	switch s {
	case "y", "Y", "yes", "Yes", "YES", "n", "N", "no", "No", "NO", "true", "True", "TRUE", "false", "False", "FALSE", "on", "On", "ON", "off", "Off", "OFF", "null", "Null", "NULL":
	default:
		if plainYAML.MatchString(s) {
			return s
		}
	}
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func (c taskCLI) note(args []string) int {
	usage := func() int {
		return c.fail(2, `usage: %s/note.sh "<text>" [--said] [--applied] [--repo owner/repo]`, c.scripts)
	}
	src, state, repo := "inferred", "waiting", ""
	var text *string
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		switch arg {
		case "--said":
			src = "said"
		case "--applied":
			state = "applied"
		case "--repo":
			if len(args) == 0 {
				return usage()
			}
			repo, args = args[0], args[1:]
		default:
			if text != nil || strings.HasPrefix(arg, "--") {
				return usage()
			}
			text = &arg
		}
	}
	if text == nil {
		return usage()
	}
	body := strings.Trim(flatten.Replace(*text), " ")
	if body == "" {
		return c.fail(2, "ERROR: empty note")
	}
	if repo != "" && !repoName.MatchString(repo) {
		return c.fail(2, "ERROR: --repo must be owner/repo (got: %s)", repo)
	}
	book := envOr("NOTEBOOK_DIR", filepath.Join(os.Getenv("HOME"), "notebook"))
	if !isDir(book) {
		return c.fail(1, "ERROR: notebook not found: %s (create it, or set NOTEBOOK_DIR)", book)
	}
	task, tab := c.noteLocation()
	attrs := fmt.Sprintf("src: %s, task: %s, tab: %s, state: %s", src, yamlValue(task), yamlValue(tab), state)
	if repo != "" {
		attrs += ", repo: " + yamlValue(repo)
	}
	now := time.Now()
	return c.record(filepath.Join(book, "notes", now.Format(time.DateOnly)+".md"), fmt.Sprintf("- %s %s {%s}", now.Format("15:04"), body, attrs), true)
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
