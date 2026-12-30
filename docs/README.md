# Docs

**You want to install or use Eigen?** Everything is at [get.eigen-platform.com/docs](https://get.eigen-platform.com/docs/), in English and [German](https://get.eigen-platform.com/docs/de/). The files here are for whoever looks inside.

## Understand it

- **[Architecture](architecture.md)**: the parts of a cell and what happens when something changes
- **[Agents](agents.md)**: how the agents work, what they may do, and how we measure them
- **[Guardrails](guardrails.md)**: the 14 rules nothing here breaks
- **[Licenses](licenses.md)**: every building block, its license and what it calls outside

## Build on it

- **[App manifest](app-manifest.md)**: the one file with which an app says what it needs
- **[Requests](requests.md)**: let people ask for software from your own app
- **[OpenAPI](../api/openapi.yaml)**: every operation. Scripts sign in [like this](guide/people.md#details)
- **[Installation in detail](installation.md)**: every setting and port, and installing without a person

## Work on it

- **[Contributing](../CONTRIBUTING.md)**: start here
- **[Testing](testing.md)**: which test belongs where, and how to run it
- **[Stories](stories.md)**: what the product promises, told by the people of a small company. Each line is tested
- **[Problems](problems.md)**: what people come with, and how well we solve it
- **[Voice](voice.md)**, **[pages](ui-rules.md)**, **[commands](cli-rules.md)**, **[API](api-rules.md)**: how everything a person meets reads, looks and behaves

## Follow it

- **[Releases](https://github.com/eigen-hq/eigen-platform/releases)**: what is new
- **[Backlog](backlog.md)**: what comes, and what stays out
- **[Status](status.md)**: what runs, with its proof. A long list to search in
- **[Decisions](decisions.md)**: why it is the way it is, each with a number (E-…). Too large for GitHub to show: search it in a clone

The pages of the website are written in [`setup/`](setup) and [`guide/`](guide) ([how](guide/README.md)) and built in [`site/`](site).
