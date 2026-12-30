# The platform's code

- Whatever the API, the operator or an agent can say, a person or their AI reads at some point: write it by docs/voice.md (below; not there? read it first). In Go: `errorf` in the API, `cell.Failure`, `cell.TimedOut` and `cell.Took` (never `5m0s`) in the operator. `TestMessagesReadLikeAPerson` refuses internal words.
- What a cell stores moves along by itself (E-670), and it costs one line. The code knows only today's form: no code paths for older data. When a change renames, removes or tightens something stored (a manifest field, a setting, an export's file, an object in `deploy/base`, an agent tool), `make check` fails and says which step to add at the end of `internal/format/steps.go`, such as `{Rename("App", "spec.needs.db", "spec.needs.database")}`. Additions need nothing: the check notes them in `internal/format/shapes`, commit that along. Never edit a step or a shape by hand to get past the check, and never move the test cell by hand instead.
- An operation, an approval, a setting or anything that happens by itself: guardrails 13 and 14 in [docs/guardrails.md](../docs/guardrails.md) first. What is special about a feature for the agents goes into a topic (`internal/agent/topics`), not into their prompt.
- Tests: unit tests beside the code, controllers with envtest ([docs/testing.md](../docs/testing.md)).

@../docs/voice.md
