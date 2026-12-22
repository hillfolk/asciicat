# asciicat

[한국어](README.md) · **English**

A terminal GitHub viewer for the current repository: browse and act on code, issues, PRs and Actions. GitHub access goes through `gh` and local work through `git`, so no extra token setup is needed.

```
 ▄▀█ █▀ █▀▀ █ █ █▀▀ ▄▀█ ▀█▀   owner/repo                         /\_/\
 █▀█ ▄█ █▄▄ █ █ █▄▄ █▀█  █    develop ↑2 ↓0 · 3 changed         ( o.o )
 [1]Code  [2]Issues  [3]PRs  [4]Actions                          > ^ <
┌─ PR (open 3) ──────────────┬─ #42 feat: term sidebar ────────────┐
│ ▸ #42 feat: term sidebar ✓ │ develop ← feat/term   CI ✓  rev 1/1 │
│   #41 fix: growthtui     ✗ │                                     │
│ ◉ #39 docs: readme       ● │ [body] files  checks  comments      │
└────────────────────────────┴─────────────────────────────────────┘
 enter/esc detail/list  h/l sub-view  f filter  r refresh  n new PR  c checkout
 space select  m merge  C comment  o browser  ? help  q quit
```

Below 80 columns the logo gives way to a one-line header. `N changed` in the header counts uncommitted files; `r` refreshes it.

(The UI text itself is in Korean.)

## Requirements

- Go 1.26 (to install or build from source)
- [`gh`](https://cli.github.com) installed and logged in (`gh auth login`)
- git
- Run it inside a repository that has a GitHub remote

If a requirement is missing, asciicat prints what is wrong and how to fix it, and exits non-zero without starting the TUI. It also only prints a notice when stdout is not a terminal.

## Install and run

```bash
go install github.com/hillfolk/asciicat@latest
# or from source
make build        # bin/asciicat

cd your-repo
asciicat
```

`asciicat version` prints the version.

`asciicat <path>` opens the repository at that directory (a subdirectory of the repository works too). Without a path it uses the current directory.

## Language

The interface and the help come in Korean and English, chosen in this order:

1. `--lang ko` or `--lang en`
2. the `ASCIICAT_LANG` environment variable (`ko` / `en`)
3. Korean when the locale (the first of `LC_ALL`, `LC_MESSAGES`, `LANG` that is set) is Korean
4. on macOS, Korean when the first language in the system preferences is Korean (even if the terminal's `LANG` is English)
5. English otherwise

Error text that comes from git and gh, and the descriptions of the `term` and `version` subcommands, are not translated.

## Mouse

- Click a tab in the tab strip to go to it.
- Click a list row to select it; click the detail panel to focus it. The focused panel has a green border.
- Click a sub-view label in the detail (body / comments, a PR's changed files / checks) to switch. On the Code tab, clicking the list panel's title moves to the next section.
- On the Actions tab, clicking the detail enters the jobs, and clicking the selected job again opens its log.
- The wheel moves the selection in a list and scrolls a detail.
- The mouse cannot start an action such as close, merge or push, and a confirmation dialog only answers to the keyboard.
- While the mouse is on, drag-selecting text in the terminal needs `shift` held (`option` in iTerm2). Turn it off with `asciicat --no-mouse`.

## Global keys

| Key | Action |
|---|---|
| `1`-`4` | Code, Issues, PRs, Actions tab |
| `tab` / `shift+tab` | Next / previous tab |
| `j` `k` `up` `down` | Move (`g` / `G` for first / last) |
| `enter` / `esc` | Open detail / back to list. `esc` does one thing at a time, in this order: cancel a bulk run, back to the list, cancel a load, clear the filter |
| `h` / `l` | Sub-view inside the detail (left-pane section on the Code tab; not in Actions) |
| `/` | Filter the list by text (`esc` clears) |
| `f` | Cycle the state filter (Issues, PRs, Actions) |
| `r` | Refresh |
| `o` | Open in the browser |
| `e` | Show the full last error |
| `?` | Help |
| `q` / `ctrl+c` | Quit (`ctrl+c` always) |

## Keys per tab

**Code** - `h`/`l` switch the left list between branches, changed files, commits, files, worktrees and the graph. The graph draws the latest 200 commits of every branch as connected lanes (one color per lane); selecting a line opens that commit. The branch section marks branches like `git branch` does: `*` for the current branch, `+` for one checked out in another worktree. Selecting such a branch shows that worktree's path and its uncommitted files above the recent commits. Set `NO_COLOR` to turn colors off.

| Key | Action | Confirms |
|---|---|---|
| `s` | Switch to the selected branch | no |
| `p` | `git pull --ff-only` | no |
| `P` | Push (sets the upstream if there is none) | yes |
| `space` / `ctrl+a` / `u` | Branch section: mark a branch / mark all visible / clear marks | no |
| `c` | Branch section: mark every merged branch (delete with `d`) | no |
| `d` | Branch section: delete the marked branches (or the one under the cursor); git refuses an unmerged one | yes |
| `D` | Branch section: force delete the marked branches (or the one under the cursor) (`git branch -D`) | yes |
| `b` | Bulk cleanup menu (from any section): pick one of delete merged branches / remove merged worktrees / prune worktree records whose folder is gone | yes |
| `d` | Worktree section: remove the selected worktree (`git worktree remove`; git refuses when changes remain) | yes |
| `c` | Worktree section: drop the records of worktrees whose folder is gone (`git worktree prune`) | yes |

Branch and worktree cleanup lives in the Code tab's branch section and worktree section (`h` twice from branches).

- The checked-out branch, a branch used by another worktree and remote branches are never deleted.
- Merged branches are labelled on the right of the list. `머지됨` (merged) means the branch is contained in the remote's default branch (`origin/HEAD`, or a local `main`/`master`); `PR 머지됨` (PR merged) means its tip is the last commit of a merged pull request, which is how a squash merge shows. `main`, `master` and `develop` are never labelled.
- Bulk cleanup: `c` marks every merged branch, `space` takes out the ones to keep, `d` deletes them in one go. A `PR 머지됨` branch loses no commits, so `d` removes it with `git branch -D`. A branch that got more commits after its pull request merged is not labelled.
- The `b` menu offers only the cleanups that have something to do. A merged worktree is one whose branch is merged; the main worktree, the one you are in and a locked one are left out. git refuses a worktree with uncommitted changes, which counts as a failure. With "also delete the branches of the removed worktrees" on, only the branches of worktrees that were actually removed are deleted.
- `esc` during a bulk delete skips the remaining items. Branches that failed stay marked for another try.
- The status line shows the deleted branch's last commit hash; `git branch <name> <hash>` brings it back.
- The main worktree, the one you are in and a locked one are not removed, and forced removal (`--force`) is not supported.

**Issues** (filter: open / assigned to me / closed)

| Key | Action | Confirms |
|---|---|---|
| `n` | New issue (`gh issue create`, hands over the screen) | - |
| `c` | Comment (`$EDITOR`) | - |
| `x` | Close | yes |
| `b` | Create and switch to a branch for the issue (`gh issue develop`, pick the base) | yes |
| `h` / `l` | Body / comments | - |

**PRs** (filter: open / mine / review requested / closed or merged)

| Key | Action | Confirms |
|---|---|---|
| `n` | New PR (`gh pr create`, hands over the screen) | - |
| `c` | Check out | no |
| `m` | Merge (choose method and branch deletion) | yes |
| `C` | Comment (`$EDITOR`) | - |
| `h` / `l` | Sub-views: body, files, checks, comments | - |

**Actions** (filter: all / current branch / failed). `enter` goes run, then jobs, then log; `esc` steps back. The list refreshes automatically.

| Key | Action | Confirms |
|---|---|---|
| `R` | Rerun (failed jobs only / all) | yes |
| `x` | Cancel an in-progress run | yes |
| `w` | Run a workflow manually (pick from a list, on the current branch) | yes |

## Bulk actions

Select several items in the Issues, PRs or Actions list and run the same action on all of them.

- Selecting: `space` toggles the current row, `ctrl+a` selects all visible rows, `u` clears the selection. Selected rows get a `◉` prefix and the list title shows the count.
- With a selection and the list focused, these keys apply to every selected item: Issues `x` (close), PRs `m` (merge), Actions `R` (rerun) and `x` (cancel). With no selection, or while viewing a detail, they act on one item.
- Only selected rows that are currently visible (pass the filter) are acted on. Rows hidden by the filter are skipped and the confirmation says how many.
- Items that do not apply (merging a PR that is not open, cancelling a run that is not in progress) are excluded and counted. With zero targets no dialog opens; the reason is shown instead.
- A confirmation always appears, showing the count and the target numbers (up to 10).
- Items run one at a time and a failure does not stop the rest. The status line then shows `N of N: A succeeded, B failed` (in Korean), and `e` shows the error per item. Succeeded items are deselected; failed ones stay selected. `esc` during a run lets the running item finish and skips items not yet started, and the summary may then end with `, 건너뜀 N` (skipped N).
- While a bulk run is in progress, no other mutating action can start in that tab.

## Confirmation dialog

Actions that are hard to undo or affect others show a one-line description and ask first.

- `y` runs it, `n` / `esc` cancels.
- `j` `k` pick an option (merge method, base branch) and `space` toggles a checkbox (delete branch after merge).
- `tab` moves the focus. `enter` presses the focused button and the default focus is Cancel, so an accidental `enter` runs nothing.

## Safety

- Terminal control characters in issue and PR text, comments, commit messages, branch names, file contents and CI logs are never interpreted; they are shown as visible text.
- The read-only git calls that run in the background to refresh the screen disable fsmonitor and optional locks (`core.fsmonitor=false`, `--no-optional-locks`), and diff/show also disable external diff and textconv (`--no-ext-diff`, `--no-textconv`). Other repository git configuration (e.g. clean/smudge filters) is not neutralized, so take care in untrusted repositories. `switch`, `pull` and `push` that you trigger run like plain git (hooks included).
- Nothing is merged, closed, pushed, rerun, cancelled, dispatched or branched without a confirmation.

## Other commands

`asciicat term` runs a child command (for example Claude Code) in an embedded terminal beside repo and code info.

## Development

```bash
make build      # bin/asciicat
make test       # go test -race ./...
make lint       # golangci-lint run
```

| Package | Role |
|---|---|
| `cmd` | Cobra root, `version`, `term`, startup checks |
| `internal/safe` | Control-character cleaning for external strings |
| `internal/cmdrun` | `gh`/`git` runner (`Runner`) and errors |
| `internal/gh` | `gh` calls and JSON parsing |
| `internal/gitinfo` | Read-only and mutating git calls |
| `internal/ui` | Root model (tabs, help, status line) |
| `internal/ui/kit` | Shared parts: list, split, confirm dialog, bulk runner |
| `internal/ui/{code,issues,prs,actions}` | The tabs |
| `internal/termui`, `internal/devterm` | For `asciicat term` |

## License

[MIT](LICENSE)
