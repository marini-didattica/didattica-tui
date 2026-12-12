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

- Go 1.26+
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
| `tab` | switch pane in the list panes; cycle tests in the grades calendar |
| `/` | fuzzy find entries in the focused pane |
| `,` | choose how to sort the focused list |
| `s` / `S` | toggle count-in-stats: the selected item / the shared manifest |
| `p` / `P` | cycle publish on/off/grade-only: the selected item / the shared manifest |
| `ctrl+u` / `ctrl+d` | previous / next class (corrections and single grades) |
| `ctrl+o` | go back to the previous view/location |
| `ctrl+i` | go forward (also `ctrl+n`; most terminals send `ctrl+i` as `tab`) |
| `1` / `2` / `3` / `4` | corrections / tests / grades / single grades (also under an open editor overlay) |
| `d` | delete what the cursor is on (a popup always asks for confirmation) |
| `u` | undo the last delete |
| `r` | reload the snapshot |
| `g` | prefix: `g s` shell (stats in grades), `g x` explorer, `g t` tests, `g g` top |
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
`↑/↓`, and press `enter` to jump to the entry; `esc` cancels. The same `/`
search works inside the pickers (for example the student list when adding a
single vote): type to filter, `enter` confirms, `esc` clears the search.

`ctrl+o` restores the previous view and cursor (including the student/attempt
under the cursor); `ctrl+i` (or `ctrl+n`) moves forward again after going back.

### Corrections · left

| key | action |
|---|---|
| `enter` | compile/watch the test + edit its manifest in the integrated editor |
| `s` / `S` | count-in-stats: this cohort manifest / the shared manifest |
| `p` / `P` | cycle publish on/off/grade-only: this cohort manifest / the shared manifest |
| `C` | compile/watch `stats.typ` and open it in zathura |
| `t` | tests mode at the manifest test |
| `e` | edit `manifest.json` in the integrated editor |
| `E` | edit `manifest.json` in the external editor |
| `n` | create a new single-grade file (choose the class; the picker defaults to the selected one) |
| `d` | delete the whole cohort (manifest, answers, corrections) |
| `ctrl+u` / `ctrl+d` | previous / next class |
| `gs` | shell in the cohort directory |
| `gx` | file manager in the cohort directory |

The left list is grouped by class; the class headers stay in place under every
sort order.

### Corrections · right

| key | action |
|---|---|
| `enter` | compile/watch the correction and edit it in the integrated editor |
| `s` / `S` | count-in-stats: this correction / the shared manifest |
| `p` / `P` | cycle publish on/off/grade-only: this correction override / the cohort manifest |
| `C` | compile/watch `stats.typ` for this cohort |
| `t` | tests mode at the **effective** test |
| `e` | edit the correction in the integrated editor |
| `E` | edit the correction in the external editor |
| `n` | add a single grade to this student (pick or create the file; the new-file class defaults to the selected one; `/` searches students) |
| `d` | delete this student's correction file |
| `ctrl+u` / `ctrl+d` | previous / next class |
| `gs` / `gx` | shell / file manager in the cohort directory |

### Tests · left

| key | action |
|---|---|
| `enter` | compile/watch the test + edit its manifest in the integrated editor |
| `c` | compile/watch the test and open it in zathura; set picker if >1 |
| `e` | edit the test descriptor in the integrated editor |
| `E` | edit the test descriptor in the external editor |
| `s` / `S` / `p` / `P` | not available on a test descriptor: toggle them on its cohort |
| `d` | delete the whole test directory |
| `gs` / `gx` | shell / file manager in the test directory |

### Tests · right

| key | action |
|---|---|
| `enter` | compile/watch the correction and edit it in the integrated editor |
| `t` | compile/watch the test set taken by the selected student |
| `e` | edit the correction in the integrated editor |
| `E` | edit the correction in the external editor |
| `s` / `S` | count-in-stats: this correction / the shared manifest |
| `p` / `P` | cycle publish on/off/grade-only: this correction override / the cohort manifest |
| `d` | delete the correction file behind this attempt |
| `gs` / `gx` | shell / file manager in the cohort directory |

The tests left pane compiles with `c`; publish and count-in-stats live on the
cohort manifest, not on the test descriptor.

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
| `enter` | single votes open the integrated editor; test votes compile and open the correction |
| `n` | add a single grade to this student (pick or create the file; the new-file class defaults to the selected one; `/` searches students) |
| `e` | edit the selected grade in the integrated editor |
| `E` | edit the selected grade JSON in the external editor |
| `5` | edit the selected individual grade |
| `a` / `A` | edit the annotation in a popup / in the integrated editor |
| `o` | override the selected correction grade |
| `s` | toggle count-in-stats for the selected grade (`x` is an alias) |
| `S` | toggle count-in-stats in the shared manifest |
| `p` | cycle publish on/off/grade-only for the selected vote (per-vote override where the backend allows it) |
| `P` | cycle publish on/off/grade-only in the manifest |
| `d` | delete the selected grade (its correction file, or the single-grade entry) |
| `t` | open the corresponding test manifest in the integrated editor |
| `c` | open the cohort's shared correction manifest in the integrated editor |
| `gt` | open the corresponding test tab |
| `gc` | open the corresponding correction tab |
| `gs` | compile/watch the cohort's `stats.typ` and open it in zathura |
| `ctrl+s` | toggle the grade details panel |
| `i` | toggle the legend overlay: colors → cohorts/tests and every card symbol |
| `gx` | toggle empty months |

The grades view groups attempts by class → student → month. Cards are colored
by cohort; press `i` for the legend overlay, a small box floating over the
calendar corner that maps each color to its cohort/test and explains every card
symbol, while `ctrl+s` toggles the details panel of the selected grade and `gs`
compiles the cohort's statistics. Every card
is exactly five cells wide: a dotted braille bar on the left (`⡇`) marks a vote
that is not fully published — yellow for `grade-only`, red for unpublished — and a solid bar on the right (`🮇`) marks an override test,
so both states can show at once. Single-digit grades are padded (`9` → `9.0`) to fill the box;
`10` and `10L` stay as they are. `⊘` marks a correction excluded from the
statistics by `count-in-stats`. Unpublished votes stay visible and editable
everywhere.
Grades use the same linear compression as `calcola-voto`: the raw score is
mapped from `0..laude-threshold` onto the manifest’s
`grade-range-min..grade-range-max`, then the manifest
`grade-hard-min`/`grade-hard-max` bounds and any correction `grade-override` are
applied. Honours are shown as `10L`; `↑` and `↓` mark a grade raised or lowered
by the hard bounds, while the selected-test panel shows the converted grade,
the override and the override reason.

### Single grades · pane 4

| key | action |
|---|---|
| `↑/↓`, `j/k` | move (files on the left, votes on the right) |
| `tab` | switch pane |
| `ctrl+u` / `ctrl+d` | previous / next class |
| `enter` / `e` | edit the selected file manifest (left) or single vote (right) in the integrated editor |
| `E` | open the selected JSON file in the external editor |
| `n` | new single-grade file (left; choose the class) / new vote in the selected file (right; choose any student of the class, `/` searches them) |
| `s` / `S` | count-in-stats: the selected file/vote / the whole file |
| `p` / `P` | cycle publish on/off/grade-only: the selected vote override / the whole file |
| `d` | delete the selected file (left) or single vote (right) |
| `/` | fuzzy find · `,` sort · `gs`/`gx` shell / files |

The left list shows one row per `single-grade` JSON file, grouped by class like
the corrections pane. The right list shows every vote of the selected file,
grouped by student (`#1`, `#2`, … for multiple grades), including unpublished
ones. `n` mirrors the calendar flow: it picks an existing file or creates a new
one, then opens the vote editor.

### Deleting

`d` deletes what the cursor is on and always asks first in a popup:

| pane | `d` removes |
|---|---|
| corrections · left | the whole cohort directory (manifest, answers, corrections) — or the single-grade file |
| corrections · right | the student's correction file |
| tests · left | the whole test directory |
| tests · right | the correction file behind that attempt |
| grades | the selected grade: its correction file, or just the entry for single votes |
| single grades | the whole file (left) or one vote (right) |

`u` undoes the last delete, restoring files byte for byte (the undo stack
lives in memory for the session, up to 30 deletions). The snapshot reloads
after every delete and undo, so the panes always match the disk.

### Manifest editor (tests, corrections, single grades)

| key | action |
|---|---|
| `hjkl` / arrows | move rows and columns |
| `ctrl+u` / `ctrl+d` | snap to the previous / next section (`alt+u` / `alt+d` too) |
| `gg` / `G` | first / last row · `0` / `$` first / last column |
| `/` | fuzzy find the rows of this editor (groups, labels, values, exercises) |
| `i` / `enter` | edit the selected value |
| `s` | substitute: edit starting from an empty value (`esc` keeps the original) |
| `o` | edit individual values per set |
| `y` / `p` | copy the value under the cursor / paste it into the selected field |
| `ctrl+o` / `ctrl+n` | back / forward across manifests opened with `m`; with no history it leaves the editor |
| `a` | show / hide the optional fields (corrections start with score + comment only) |
| `ge` | open the selected exercise file in the external editor |
| `e` | edit the selected multiline field in the external editor |
| `gt` / `gc` | in a correction editor: go to its test / correction in the corresponding pane |
| `m` | open the corresponding manifest (correction → cohort, single grade → cohort file) |
| `t` | open the referenced test manifest (correction manifests) |
| `c` | compile/watch the current test or correction and open the PDF viewer |
| `space` | toggle a boolean property |
| `enter` | save the edited value |
| `shift+enter` | insert a newline in a multiline value (`alt+enter` and `ctrl+j` work too) |
| `E` | open the whole file in the external editor |
| `1`–`4` | switch pane; the overlay hides in the pane you leave and is restored when you come back (number keys or `ctrl+o`) |
| `esc` | close the editor |

In a multiline value (comments, annotations) `enter` saves the comment and
`shift+enter` inserts a newline; the arrows (and `ctrl+u`/`ctrl+d`) move through
the text. `shift+enter` uses the terminal's enhanced keyboard reporting (Kitty
protocol / `modifyOtherKeys`), which the TUI enables automatically; terminals
that do not support it still fall back to plain `enter`. Long lines wrap in
both the table and the edit box — nothing is ever cut with an ellipsis. The
correction editor ends with a score summary computed live from the scores being
edited: points, converted grade and the final grade
after the manifest bounds, rounding and any override, followed by the same
`↑ ↓ ◆` symbols as the calendar and the correction's own adjustment note.
Scrolling keeps the cursor near the middle of the box.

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
The collapsible right panel shows the details of the selected grade
(`ctrl+s`), while `gs` compiles the cohort's `stats.typ` and `i` toggles a
small legend overlay (colors → cohorts/tests, symbols)
floating over the calendar. Override tests carry a solid right border; a dashed
left border marks unpublished votes (red) or grade-only votes (yellow). Grades are aligned under their cohort
inside each month, and month columns widen when a month contains more tests.
From a selected grade, `enter` opens the integrated editor (test votes compile
first), `e` edits it, `t` opens the test manifest and `c` the cohort's shared
correction manifest in the integrated editor; `gt`/`gc` jump to the test or
correction view.
`/` searches students in the current class.

**Single grades:** the fourth pane lists the class-level `single-grade` JSON
files under `corrections/<class>/`, grouped by class. The right list shows the
votes of the selected file grouped by student; `n` adds a new vote (creating the
file when needed) and unpublished votes stay visible (dotted left border in the
calendar, `not published` in the details).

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
- `scripts/lib/additional-grades.ts`: audit records keep their effective
  `publish` flag, so unpublished single votes stay visible to the TUI (only the
  published ones are staged by the build).
- `scripts/lib/publish-flags.ts`: `correctionPublishState()`/`correctionPublished()`/`cohortPublished()`,
  shared by the TUI snapshot, the publish step and the grade summaries.
- `scripts/tui.ts`: the JSON snapshot CLI (every student and attempt carries
  `published`/`publishState`, manifests carry `gradeRounding`).
- `misc/correction.schema.json`: corrections accept an `on`/`off`/`grade-only` `publish` override.
- `.gitignore`: ignores `.didattica-tui/`.

Keeping these in `materiale` avoids duplicating exam parsing/scoring in Go and
keeps the TUI aligned with the site build and the Typst PDFs.
