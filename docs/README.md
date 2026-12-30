# Docs

**You want to install or use Eigen?** Everything is at [get.eigen-platform.com/docs](https://get.eigen-platform.com/docs/), in English and [German](https://get.eigen-platform.com/docs/de/). The files here are for whoever looks inside.

## Understand it

| | |
|---|---|
| [Architecture](architecture.md) | The parts of a cell and what happens when something changes |
| [Agents](agents.md) | How the agents work, what they may do, and how we measure them |
| [Guardrails](guardrails.md) | The 14 rules nothing here breaks |
| [Licenses](licenses.md) | Every building block, its license and what it calls outside |

## Build on it

| | |
|---|---|
| [App manifest](app-manifest.md) | The one file with which an app says what it needs |
| [Requests](requests.md) | Let people ask for software from your own app |
| [OpenAPI](../api/openapi.yaml) | Every operation. Scripts sign in [like this](guide/people.md#details) |
| [Installation in detail](installation.md) | Every setting and port, and installing without a person |

## Work on it

| | |
|---|---|
| [Contributing](../CONTRIBUTING.md) | Start here |
| [Testing](testing.md) | Which test belongs where, and how to run it |
| [Stories](stories.md) | What the product promises, told by the people of a small company. Each line is tested |
| [Problems](problems.md) | What people come with, and how well we solve it |
| [Voice](voice.md), [pages](ui-rules.md), [commands](cli-rules.md), [API](api-rules.md) | How everything a person meets reads, looks and behaves |

## Follow it

| | |
|---|---|
| [Releases](https://github.com/eigen-hq/eigen-platform/releases) | What is new |
| [Backlog](backlog.md) | What comes, and what stays out |
| [Status](status.md) | What runs, with its proof. A long list to search in |
| [Decisions](decisions.md) | Why it is the way it is, each with a number (E-…). Too large for GitHub to show: search it in a clone |

The pages of the website are written in [`setup/`](setup) and [`guide/`](guide) ([how](guide/README.md)) and built in [`site/`](site).
