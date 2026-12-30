# Installing and running a cell

- What a script here prints or asks (`install.sh`, `remove.sh`, `ui.sh`, `watch.sh`, and `get.sh` above) follows [docs/cli-rules.md](../docs/cli-rules.md): read it before you change that. Every sentence has its German in `words.sh`.
- Never run a piece of these scripts on your own machine (E-1116, "Do not" in the main CLAUDE.md).
- A changed object in `base` or a setting a cell stores: `make check` says whether it needs a step in `internal/format/steps.go` (E-670, `internal/CLAUDE.md`).
