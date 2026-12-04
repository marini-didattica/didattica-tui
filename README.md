# didattica-tui

A lazygit-style terminal UI for the `materiale` repository: browse correction
cohorts and tests, inspect scores and overrides, and launch `typst watch`,
`zathura` and `nvim` without leaving the terminal.

The TUI is a presentation/launcher layer. The authoritative data model stays in
`materiale`:

- `materiale/scripts/tui.ts state` produces one JSON snapshot;
- structural diagnostics come from `auditExams()`;
- totals, sets, max points and grades come from the canonical Typst loaders via
  `typst eval` (`load-correction`, `load-exam`, `calcola-voto`);
- `stats.typ` / correction entry points are generated with the same helpers used
  by the site build.

## Requirements

- Go 1.24+
- `bun` (runs `materiale/scripts/tui.ts`)
- `typst` 0.15.1 (or a compatible version)
- `zathura` for PDF previews
- `nvim` (or another editor configured below)

## Build and run

```sh
cd didattica-tui
go build -o didattica-tui .

cd ../materiale
../didattica-tui/didattica-tui
```

The CLI is intended to be run from the `materiale` root. For development from
this directory:

```sh
go run . --root ../materiale
```

Useful flags:

| flag | meaning |
|---|---|
| `--root <dir>` | explicit materiale root |
| `--config <file>` | explicit config file |
| `--print-config` | print the config path and file, then exit |
| `--check` | load the snapshot and print a summary, then exit |
| `--version` | print the version |

## Configuration

On first run the TUI creates:

```text
$XDG_CONFIG_HOME/didattica-tui/config.toml
```

(`os.UserConfigDir()` is used on platforms without `XDG_CONFIG_HOME`.)

The file format is **TOML for now and provisional**; the final format can be
changed later without touching the rest of the application.

```toml
editor = "nvim"
shell = ""                     # empty -> $SHELL
explorer = "xdg-open"
typst = "typst"                # executable; use a wrapper for extra args
zathura = "zathura"
bun = "bun"                    # executable
cache_dir = ".didattica-tui"   # relative to materiale root; keep it inside the root
refresh_after_editor = true
highlight_selected_row = true  # highlight the selected Grades calendar row

[terminal]
# "current": suspend the TUI and open the shell in this terminal
# "window":  launch command with the selected directory as its cwd
mode = "current"
command = "alacritty"
```

All TUI options live in this file. `$EDITOR` / `$VISUAL` / `$SHELL` are only
used when the corresponding field is empty.

## Keys

### Global

| key | action |
|---|---|
| `↑/↓`, `j/k` | move |
| `tab` | switch pane |
| `/` | fuzzy find entries in the focused pane |
| `,` | choose how to sort the focused list |
| `ctrl+o` | go back to the previous view/location |
| `ctrl+i` | go forward (also `ctrl+n`; most terminals send `ctrl+i` as `tab`) |
| `1` / `2` / `3` | corrections / tests / grades |
| `r` | reload the snapshot |
| `g` | prefix: `g s` shell, `g x` explorer, `g t` tests, `g g` top |
| `?` | keybindings for the current context |
| `q` / `ctrl+c` | quit |
| `esc` | close overlay / cancel `g` |

### Mouse

Mouse support is enabled by default:

- Click a row in the left/right list to select it. Click the selected left row
  to focus the right pane; click the selected right row to open its correction.
- In Grades, click a class tab, student row, month cell, or grade card. Clicking
  the already selected grade opens the corresponding correction. The mouse
  wheel scrolls the student list.
- Click a picker/finder result to confirm it. Click outside a modal to close it;
  the wheel scrolls overlays, pickers and finders.
- Click the `1 corrections` / `2 tests` / `3 grades` header chips to switch view.

### Sorting and finding

Press `,` to list the sort methods available for the focused list. Pick one
with `↑/↓` + `enter`, its number, or its letter:

| key | order |
|---|---|
| `n` / `N` | name ascending / descending |
| `d` / `D` | date ascending / descending (corrections left list; other lists have no date in the snapshot) |
| `g` / `G` | grade ascending / descending (right pane only) |

Press `/` to fuzzy find in the focused pane. Type to filter, move with
`↑/↓`, and press `enter` to jump to the entry; `esc` cancels.

`ctrl+o` restores the previous view and cursor (including the student/attempt
under the cursor); `ctrl+i` (or `ctrl+n`) moves forward again after going back.

### Corrections · left

| key | action |
|---|---|
| `enter` | focus the student list |
| `s` | compile/watch `stats.typ` and open it in zathura |
| `t` | compile/watch the manifest test and open it in zathura |
| `gt` | tests mode at the manifest test |
| `e` | edit `manifest.json` |
| `gs` | shell in the cohort directory |
| `gx` | file manager in the cohort directory |

### Corrections · right

| key | action |
|---|---|
| `enter` | compile/watch the correction, open zathura, then nvim on the JSON |
| `s` | compile/watch `stats.typ` for this cohort |
| `t` | compile/watch the **effective** test and open it in zathura |
| `gt` | tests mode at the **effective** test (override-aware) |
| `e` | edit the correction JSON |
| `gs` / `gx` | shell / file manager in the cohort directory |

### Tests · left

| key | action |
|---|---|
| `enter` | focus the student list |
| `c` | compile/watch the test and open it in zathura; set picker if >1 |
| `e` | edit the test descriptor |
| `gs` / `gx` | shell / file manager in the test directory |

### Tests · right

| key | action |
|---|---|
| `enter` | compile/watch the correction, open zathura, then nvim on the JSON |
| `t` | compile/watch the test set taken by the selected student |
| `e` | edit the correction JSON |
| `gs` / `gx` | shell / file manager in the cohort directory |

The tests left pane intentionally has no `s` / `t` shortcuts; it has `c` instead.

### Grades · calendar

| key | action |
|---|---|
| `[` / `]` | previous / next class |
| `H` / `L` | previous / next month |
| `←/→`, `h/l` | previous / next grade for the selected student |
| `0` / `$` | first / last grade for the selected student |
| `↑/↓`, `j/k` | previous / next student |
| `K` / `J` | move 5 students up / down |
| `tab` / `shift+tab` | cycle tests inside the selected month cell |
| `/` | fuzzy find a student in the selected class |
| `enter` | compile/watch the correction, open zathura, then nvim on the JSON |
| `e` | edit the correction JSON |
| `t` | open the corresponding test tab |
| `c` | open the corresponding correction tab |
| `s` | toggle the legend + student stats panel |
| `x` | toggle empty months |

The grades view groups attempts by class → student → month. Cards are colored
by cohort; the right panel shows the cohort/manifest-test legend together with
the selected student’s stats. A small `▎` stripe marks a student who took an
override test from `correction.json`; `⊘` marks a correction excluded from the
statistics by `count-in-stats`.
Grades use the same linear compression as `calcola-voto`: the raw score is
mapped from `0..laude-threshold` onto the set’s `grade-min..grade-max`, then the
manifest `min-grade`/`max-grade` bounds and any correction `grade-override` are
applied. Honours are shown as `10L`; `↑` and `↓` mark a grade raised or lowered
by the hard bounds, while the selected-test panel shows the converted grade,
the override and the override reason.

## What the panes show

**Corrections left:** `class / cohort`, manifest `test`, `date`, `publish`,
`force-publish`, answer-folder count, correction count, class size. Invalid
entries are dimmed and carry a `⚠` count.

**Corrections right:** students with a correction first, then answer-only
students muted. Each student row shows a coloured `voto x/10` tag under the
name. The detail box shows the set, effective test, total/max, grade, lode, and
every manifest field overridden by the correction. Overrides are marked with
`⚑` / `override`.

**Tests left:** each test's sets, per-set `max-points` and `laude-threshold`,
student/class counts. Invalid tests are dimmed.

**Tests right:** students who took the test in a cohort whose manifest points to
it, grouped by `CLASS · cohort`; then students who took it through a per-student
`"test"` override in their correction JSON, again grouped by their cohort. Each
attempt row also shows a `voto x/10` tag under the student name. The detail box
shows set, total/max, grade and overrides.

**Grades:** a class calendar with students as rows and months as columns. Each
colored card is one test taken by that student; the color identifies the cohort.
The collapsible right panel contains the cohort/manifest-test legend and the
selected student's stats. Override tests carry a `▎` stripe. Grades are aligned
under their cohort inside each month, and month columns widen when a month
contains more tests. From a selected grade, `enter` opens the correction as
usual, `e` edits its JSON, `t` jumps to the test view and `c` to the correction
view. `/` searches students in the current class.

## How compilation works

- A correction entry point is generated with `renderCorrectionStub()`.
- A stats entry point is generated with `renderStatsStub()`.
- A test entry point is generated with `renderExamStub()`.
- Entry files and PDFs live under `materiale/.didattica-tui/entries/…`
  (gitignored). Typst requires the source to be inside the `--root`, hence the
  cache lives inside the materiale checkout.
- `typst compile` runs once, then zathura opens, then `typst watch` stays alive.
  Only one watcher is active; switching entries stops the previous one.
- Zathura is left to reload on file changes, as it does when you run
  `typst watch` manually. If your zathura setup does not reload, press `R` in
  zathura.

## Development

```sh
go test ./...
go vet ./...
```

Integration tests (they use the sibling `../materiale` checkout and compile a
real correction) are opt-in:

```sh
DIDATTICA_TUI_INTEGRATION=1 go test ./...
```

## Materiale backend changes

The TUI relies on a few small additions in `materiale`:

- `scripts/lib/exams.ts`: `auditExams()` returns per-test/per-cohort/
  per-correction issues; `validateExams()` is a thin throwing wrapper.
- `scripts/lib/corrections.ts`: exported `renderCorrectionStub()`.
- `scripts/lib/stats.ts`: exported `renderStatsStub()` and
  `countAnswerFolders()`.
- `scripts/lib/students.ts`: shared `readStudents()`.
- `scripts/tui.ts`: the JSON snapshot CLI.
- `.gitignore`: ignores `.didattica-tui/`.

Keeping these in `materiale` avoids duplicating exam parsing/scoring in Go and
keeps the TUI aligned with the site build and the Typst PDFs.
