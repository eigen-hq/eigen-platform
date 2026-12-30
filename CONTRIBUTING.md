# Contributing

A bug, a question, an idea: [open an issue](https://github.com/eigen-hq/eigen-platform/issues). Code: read on. For something large, open an issue first, so nobody builds what does not fit.

## See it run

| | You need | |
|---|---|---|
| The console on made-up data | Node.js | `make console-mock`, then `http://localhost:5210` |
| A whole cell, gone again on Ctrl-C | Docker, Go, Node.js | `make world` |
| A cell that stays | Docker, Go, Node.js | `make cell-up`, `make status`, `make cell-down` |

`make help` lists everything else.

## Make a change

1. Fork, branch, change. How we build and what we never do: [CLAUDE.md](CLAUDE.md). It is written for coding agents and holds for people too.
2. Run `make check`. It takes the parts you touched, in seconds to minutes.
3. Did a page or a command change? Look at it: `make look PAGE=/backups` or `make look CLI="apps list"`. Put the picture into the pull request.
4. Open the pull request: one topic, [Conventional Commits](https://www.conventionalcommits.org), and why.

A bug comes with the test that would have caught it. [Which test belongs where](docs/testing.md).

## Where things are

| Folder | What it holds |
|---|---|
| `api/` | The contract of the API and the Kubernetes types |
| `internal/`, `cmd/` | Operator, API, agents and the command `eigen`, in Go |
| `console/` | The console, in Svelte |
| `catalog/` | The apps one can install, a folder each |
| `deploy/`, `get.sh` | The installation |
| `test/` | Whole cells to test on, and the tests that need one |
| `docs/` | [All docs](docs/README.md) |

## Your first pull request

We need your yes to our [Contributor License Agreement](CLA.md), once. You keep the copyright in your work; [why we ask](LICENSING.md#contributions). Put this sentence into the description:

> I have read CLA.md (version 1.0) and agree to it for this and all my future contributions to this project.

If you contribute for your employer or another entity, name it in the same sentence ("... on behalf of <entity>"). We keep a record of who agreed.
