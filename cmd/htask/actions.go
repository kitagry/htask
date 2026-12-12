package main

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/kitagry/htask/actionsmd"
	"github.com/kitagry/htask/ghref"
	"github.com/kitagry/htask/internal/actionsbuild"
	"github.com/kitagry/htask/internal/herdr"
)

// Kinds of lint violations.
const (
	// lintRef is a PR / issue reference that is not a link.
	lintRef = "ref"
	// lintNoID is an open item without an ID, which the human cannot answer.
	lintNoID = "no-id"
)

type lintViolation struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
	Kind string `json:"kind"`
	Ref  string `json:"ref,omitempty"`
}

func (v lintViolation) String() string {
	if v.Kind == lintNoID {
		return fmt.Sprintf("%s:%d: item has no ID", v.File, v.Line)
	}
	return fmt.Sprintf("%s:%d: %s is not a link", v.File, v.Line, v.Ref)
}

// lintFile returns the violations of one file in the order of their place.
func lintFile(path, src string) []lintViolation {
	var vs []lintViolation
	for _, sec := range actionsmd.Parse(src).Sections {
		for _, it := range sec.Items {
			// Done items need no answer. Status, not Mark, tells them, since
			// "→ ✅" is appended to an item that keeps its mark.
			if it.Mark != "" && it.Status(sec.Heading) != actionsmd.MarkDone && !it.HasID() {
				vs = append(vs, lintViolation{File: path, Line: it.Line, Col: 1, Kind: lintNoID})
			}
		}
	}
	for _, r := range ghref.Find(src) {
		vs = append(vs, lintViolation{File: path, Line: r.Line, Col: r.Col, Kind: lintRef, Ref: r.Text})
	}
	slices.SortStableFunc(vs, func(a, b lintViolation) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Col, b.Col))
	})
	return vs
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
		violations = append(violations, lintFile(path, srcs[i])...)
	}

	if *asJSON {
		if err := json.MarshalWrite(stdout, violations); err != nil {
			fmt.Fprintf(stderr, "htask actions lint: %v\n", err)
			return exitFail
		}
		fmt.Fprintln(stdout)
	} else {
		for _, v := range violations {
			fmt.Fprintln(stdout, v)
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
