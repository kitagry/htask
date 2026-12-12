# htask

CLI behind the [herdr-task](https://github.com/kitagry/dotfiles/tree/master/.claude/skills/herdr-task) skill: task workspaces, `ACTIONS.md` and `TASK.md` tooling for herdr.

The skill's shell scripts are being moved into this binary step by step. The scripts stay as the entry points and call `htask`.

## Install

```sh
mise use -g github:kitagry/htask
```

or

```sh
go install github.com/kitagry/htask/cmd/htask@latest
```

## Commands

Commands take the form `htask <noun> <verb>`.

| Command | Description |
|---|---|
| `htask version` | Print the htask version |
| `htask actions build [--board-url URL]` | Rebuild `ACTIONS.md` and `ACTIONS.compact.md` in the tasks root from every task, and update herdr's sidebar counts |
| `htask taskmd add-repo <TASK.md> <line>` | Append `<line>` to the end of `## Repos` |
| `htask taskmd done <TASK.md> <label>` | Move the ``- `<label>`: ...`` line to the end of `## Done` |
| `htask taskmd label <TASK.md> <name>` | Print the label that `<name>` (a label or its directory name) refers to |
| `htask taskmd dir-name <label>` | Print the worktree directory name of a tab label |
| `htask taskmd close [--date YYYY-MM-DD] <TASK.md>` | Add `closed: <date>` under `created:` |
| `htask actions lint [--json] <ACTIONS.md>...` | Report PR / issue references that are not links and open items without an ID. Exits 0 when clean, 1 on violations, 2 on usage errors |

### `htask actions build`

Collects the open items of every `<root>/<task>/ACTIONS.md` and of `<root>/.master-actions.md` into `<root>/ACTIONS.md`, one `## <mark>` section per status (✅ items are dropped). Item IDs become `<task>#<ID>`; an item without an ID is copied as it is, and references are linked where the repo is known:

- `owner/repo#N` always (the owner must be a valid GitHub name); `repo#N` when `repo` is a repo of the tasks and no two owners share the name. `<task>#N` is an item, never a repo
- `PR #N`, `issue #N`, `Closes` / `Fixes` / `Refs` / `Part of #N` (any case, with an optional `:` and up to three spaces) when the task has one repo: the one of its open tabs (`## Repos` in `TASK.md` and git checkouts in the task directory), or of its finished tabs (`## Done`) when none is open
- `#N` right after a GitHub link on the same line (`gadget#1 / #2`, `[gadget#1](...) , #2`); any other bare `#N` is left alone, and so is `#1.2` or `#1-x`

The rules are those of `ghref.Resolver`, which herdr-board uses too.

`ACTIONS.compact.md` keeps only the headings and each item's first line. With a board URL, each `<task>#<ID>` links to `<URL>/<task>/ACTIONS.md`. A file is rewritten only when more than its time changed. Then each herdr workspace gets the count of its open items (🔴🟠🟢) as the `$actions` sidebar token: the master workspace from `<root>/ACTIONS.md`, a task workspace from its own file.

| Environment | Default | |
|---|---|---|
| `HERDR_TASKS_ROOT` | `~/tasks` | tasks root |
| `HERDR_BOARD_URL` | | herdr-board's docs URL; `--board-url` overrides it |
| `MASTER_WORKSPACE` | `master` | label of the master workspace |

### `htask actions lint`

PRs and issues in `ACTIONS.md` must be written as `[repo#N](https://github.com/<owner>/<repo>/pull/N)` (`/issues/N` for issues). The human answers an item by its ID, so each open item (🔴🟠🟢⏳) needs one. The lint prints one line per violation:

```
ACTIONS.md:3: PR #42 is not a link
ACTIONS.md:5: item has no ID
```

With `--json`, each violation has `"kind"`: `"ref"` for a reference (with `"ref"`, its text) or `"no-id"` for an item without an ID.

Flagged: `owner/repo#N`, `repo#N`, `PR #N` / `PRs #N` / `issue #N`, and bare `#N`.
Not flagged: the item ID at the head of an item, in the form `([A-Z]+-?)?[0-9]+[a-z]?` (`- **🟠 3 ...`, `M1`, `16a`, `CI-9`), a list of them (`10・11`, `1〜9`), or `<task>#<ID>` after a status mark in aggregated files; `ACTIONS 12` / `ACTIONS #12`; anything inside Markdown links, URLs, code spans, code blocks and HTML comments. Anything else at the item head, such as `- **✅ #688 ...`, is still flagged.

### `htask taskmd`

Edits `TASK.md` in place, as the herdr-task scripts did with awk: the file is written to a temporary file and renamed over the old one (the target of a symlink), keeping its mode. A file the edit does not change is not written. Exit codes: 0 on success, 1 when the file cannot be read or written, 2 on usage errors. The commands that edit print nothing.

- `add-repo`: the line goes after the last line of the first section whose heading starts with `## Repos`, above the blank lines before the next `## ` heading. Without that section the file is left as it is
- `done`: the first line in the file that starts with ``- `<label>`:``, with the indented lines under it, moves after the last line of the last section whose heading starts with `## Done`. Without one, a blank line and `## Done` are added at the end first. Without the line the file is left as it is
- `label`: prints the label of the first ``- `<label>`:`` line whose label or directory name is `<name>`, else `<name>` itself (also when `TASK.md` does not exist)
- `dir-name`: each character other than `[A-Za-z0-9._-]` becomes `-` (`bqls#671` → `bqls-671`)
- `close`: `closed: <date>` (default today) goes under `created:` on the second line, or becomes the second line. A file of one line, or one with `closed:` there already, is left as it is

A last line without a newline gets one.

## Packages

Shared with other tools such as herdr-board:

- [`ghref`](https://pkg.go.dev/github.com/kitagry/htask/ghref): GitHub references in Markdown that are not links
- [`actionsmd`](https://pkg.go.dev/github.com/kitagry/htask/actionsmd): items of `ACTIONS.md`, per task and aggregated
- [`taskmd`](https://pkg.go.dev/github.com/kitagry/htask/taskmd): `## Repos` / `## Done` of `TASK.md`, and the edits of `htask taskmd`

## License

MIT
