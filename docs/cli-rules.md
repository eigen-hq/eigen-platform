# Rules for what runs in a terminal

They hold for every command of ours: `eigen`, the installation, `cell-remove`, `cellctl` (E-1871, E-1890, E-1900). The bar is GitHub's `gh`: people who have never read its manual get along with it, and scripts are built on it. Where a rule gets in the way of the person at the terminal, the person wins; the pull request says why.

## For a person

1. **The answer first, in one screen.** `eigen status` says whether all is well before it lists anything. What was asked for stands at the top, the rest behind `view` or `--details`. Never a wall of text ([voice.md](voice.md)): one question at a time, what is done folds into one line, and `?` explains for whom wants it (E-1872).
2. **The thing, then the deed**: `apps list`, `people invite`. The same words as in the console and the API. The verbs are `list`, `view`, `create`, `remove` and what people really say (`invite`, `restart`). A new verb only when none of these fits. Only what we alone have stands in front: `ask`, `inbox`, `deploy`.
3. **Leave something out and it helps**: a name left out becomes a list to pick from, a typo the command that was meant.
4. **It says what comes next**, as a command to copy: `→ eigen changes view wiki`. One, at most two.
5. **Something moves within a tenth of a second.** Whatever takes longer says what it does right now, and at the end what it did and for how long.
6. **A table fits 80 columns.** What one types next (the name) and how it stands are never cut; reasons and descriptions are. An empty column goes. A column that repeats what the name says already goes too.
7. **Color means something or is not there**: green runs, orange wants a look, red is down, blue is under way, gray is beside the point. The sign or the word says it too (`● running`), since color may be missing. Marks: `✓` done, `✗` failed, `→` next, `!` look here.
8. **Before what cannot be undone it asks**, by the name of the thing, and says what is lost. `--yes` answers beforehand.
9. **A failure reads like every message of ours** ([voice.md](voice.md)): what happened, why, the command that solves it. The technical text only with `--debug`.
10. **Help is a page of the product.** The most used first, one line each, in people's words, with examples that work as they stand.

## For a script and an AI

11. **Every value can be given beforehand**: as an option, a setting in a file or the environment. What has a sensible default is not asked for. What is required is asked for at a terminal; without one, or with `--no-input`, the command stops before it changes anything and names all that is missing at once, with the option and the key.
12. **What it ends with**: 0 done, 1 failed (trying again can help), 2 something is missing or wrong. Further codes only where the documentation names them (`eigen`: 3 sign in, 4 waits for a yes, 130 canceled).
13. **`--json` is for programs**: it asks nothing, stdout holds JSON and nothing else, stderr the rest. One document for each command. Only where the course itself counts (an installation, a log) one object per line, each with the whole state, the last one the result. A failure has `error`, `retry` and what the API gives with it (E-519). A field that is there stays.
14. **The answer goes to stdout, everything around it to stderr.** Into a pipe go tabs, whole values and exact times, without a head, colors or movement. `NO_COLOR` holds everywhere.
15. **Secrets go only into the file, the environment or a hidden prompt**, never into an option: others on the machine can read those.

## Look at it

`make look CLI="apps list"` runs the command on made-up data in a terminal and takes a picture of it in dark and light (`.look/`); `COLS=80` makes it narrow, `CELL_LANG=de LANG=de_DE.UTF-8` German. Look at the usual case, at nothing to show, at a failure (`CLI="apps view nope"`) and at `--help`. The installation: `test/first.sh` records what a person saw.

What to ask of a picture: does the first line answer the question? What would I type next, and does it stand there? What could go without anybody missing it?

## What a test holds

`internal/cli`: every command answers in JSON and exists in the contract, fields do not vanish (`testdata/fields.txt`), all is said in German, a table keeps names and states whole.

## Learned from

[GitHub CLI, Primer](https://primer.style/native/cli/foundations) (the thing and the deed, marks beside colors, what a pipe gets), [Command Line Interface Guidelines](https://clig.dev/) (people first, stdout and stderr, the next command, a sign of life within 100 ms), read on 2026-12-30.
