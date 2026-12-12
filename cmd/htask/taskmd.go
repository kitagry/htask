package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/kitagry/htask/taskmd"
)

// now is replaced in tests.
var now = time.Now

func runTaskmdAddRepo(args []string, _, stderr io.Writer) int {
	fs := newFlagSet("taskmd add-repo", "<TASK.md> <line>", stderr)
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 2 {
		fs.Usage()
		return exitUsage
	}
	line := fs.Arg(1)
	return editFile("taskmd add-repo", fs.Arg(0), stderr, func(src string) string { return taskmd.AddRepo(src, line) })
}

func runTaskmdDone(args []string, _, stderr io.Writer) int {
	fs := newFlagSet("taskmd done", "<TASK.md> <label>", stderr)
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 2 {
		fs.Usage()
		return exitUsage
	}
	label := fs.Arg(1)
	return editFile("taskmd done", fs.Arg(0), stderr, func(src string) string { return taskmd.MoveToDone(src, label) })
}

func runTaskmdLabel(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("taskmd label", "<TASK.md> <name>", stderr)
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 2 {
		fs.Usage()
		return exitUsage
	}
	// A task without TASK.md has no lines to resolve against, so the name
	// is the label as given, as for a name no line matches.
	b, err := os.ReadFile(fs.Arg(0))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(stderr, "htask taskmd label: %v\n", err)
		return exitFail
	}
	fmt.Fprintln(stdout, taskmd.ResolveLabel(string(b), fs.Arg(1)))
	return exitOK
}

func runTaskmdDirName(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("taskmd dir-name", "<label>", stderr)
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return exitUsage
	}
	fmt.Fprintln(stdout, taskmd.DirName(fs.Arg(0)))
	return exitOK
}

func runTaskmdClose(args []string, _, stderr io.Writer) int {
	fs := newFlagSet("taskmd close", "[--date YYYY-MM-DD] <TASK.md>", stderr)
	date := fs.String("date", "", "the date to write (default today)")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return exitUsage
	}
	if *date == "" {
		*date = now().Format(time.DateOnly)
	} else if _, err := time.Parse(time.DateOnly, *date); err != nil {
		fmt.Fprintf(stderr, "htask taskmd close: --date must be YYYY-MM-DD (got %q)\n", *date)
		return exitUsage
	}
	return editFile("taskmd close", fs.Arg(0), stderr, func(src string) string { return taskmd.Close(src, *date) })
}

// editFile rewrites path with edit, through a temporary file renamed over it,
// so a reader never sees half a file. The file keeps its mode, and a symlink
// stays a symlink. A file the edit leaves as it is is not written.
func editFile(name, path string, stderr io.Writer, edit func(string) string) int {
	if err := rewrite(path, edit); err != nil {
		fmt.Fprintf(stderr, "htask %s: %v\n", name, err)
		return exitFail
	}
	return exitOK
}

func rewrite(path string, edit func(string) string) (err error) {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	// Renaming over a symlink would replace it with a regular file.
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	src := string(b)
	out := edit(src)
	// Watchers of TASK.md should not wake for a no-op edit.
	if out == src {
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.WriteString(out); err != nil {
		return err
	}
	if err := tmp.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	// Without this, a crash right after the rename can leave an empty file.
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
