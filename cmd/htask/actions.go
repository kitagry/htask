package main

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/kitagry/htask/ghref"
	"github.com/kitagry/htask/internal/actionsbuild"
	"github.com/kitagry/htask/internal/herdr"
)

type lintViolation struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
	Ref  string `json:"ref"`
}

func runActionsLint(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("actions lint", "[--json] <ACTIONS.md>...", stderr)
	asJSON := fs.Bool("json", false, "print violations as a JSON array")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return exitUsage
	}

	// Read every file before printing anything, so a typo in the last path
	// does not leave a partial report behind.
	srcs := make([]string, fs.NArg())
	for i, path := range fs.Args() {
		b, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(stderr, "htask actions lint: %v\n", err)
			return exitUsage
		}
		srcs[i] = string(b)
	}

	violations := []lintViolation{}
	for i, path := range fs.Args() {
		for _, r := range ghref.Find(srcs[i]) {
			violations = append(violations, lintViolation{File: path, Line: r.Line, Col: r.Col, Ref: r.Text})
		}
	}

	if *asJSON {
		if err := json.MarshalWrite(stdout, violations); err != nil {
			fmt.Fprintf(stderr, "htask actions lint: %v\n", err)
			return exitFail
		}
		fmt.Fprintln(stdout)
	} else {
		for _, v := range violations {
			fmt.Fprintf(stdout, "%s:%d: %s is not a link\n", v.File, v.Line, v.Ref)
		}
	}
	if len(violations) > 0 {
		return exitFail
	}
	return exitOK
}

func runActionsBuild(args []string, _, stderr io.Writer) int {
	fs := newFlagSet("actions build", "[--board-url URL]", stderr)
	boardURL := fs.String("board-url", os.Getenv("HERDR_BOARD_URL"), "herdr-board's docs URL to link items to (default $HERDR_BOARD_URL)")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 0 {
		fs.Usage()
		return exitUsage
	}
	root, err := tasksRoot()
	if err != nil {
		fmt.Fprintf(stderr, "htask actions build: %v\n", err)
		return exitFail
	}
	b := actionsbuild.Builder{TasksRoot: root, BoardURL: *boardURL, Now: time.Now}
	if err := b.Build(); err != nil {
		fmt.Fprintf(stderr, "htask actions build: %v\n", err)
		return exitFail
	}
	master := os.Getenv("MASTER_WORKSPACE")
	if master == "" {
		master = "master"
	}
	// A herdr that hangs must not keep the build, run from hooks, from ending.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := actionsbuild.Report(ctx, herdr.CLI{}, root, master); err != nil {
		fmt.Fprintf(stderr, "htask actions build: %v\n", err)
		return exitFail
	}
	return exitOK
}

// tasksRoot is where the task directories are: $HERDR_TASKS_ROOT, or ~/tasks.
func tasksRoot() (string, error) {
	if root := os.Getenv("HERDR_TASKS_ROOT"); root != "" {
		return root, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "tasks"), nil
}
