# The guide

The guide for the people who run a cell, by task (E-406, E-409). Each `.md` file here except this one is a section. The release embeds them; the API fills in the cell's domain, serves them at `GET /v0/guide` for the console's Guide page and its help on every page, and writes them into the context index, where the cell's agents and people's own assistants find them (`searchContext`). Agents answer how-to questions from it and show a section as a Guide block. A change to what people do updates its section in the same commit (`CLAUDE.md`).

## Who reads it

An IT admin of a small company who is often not technical (E-404), and the agents and assistants answering them. Write for the admin: plain words, their goal first, then the steps. Explain a term the first time it appears. Describe only what runs today, from the code, `docs/status.md` and `docs/decisions.md`; never what is planned.

## A section

```
---
title: "Bring data back"
summary: "Restore an app to an earlier backup, or look into one without touching the app."
area: Data and backups
icon: restore
page: /backups
---
The body in Markdown.
```

- `title`: the task in the admin's words, short (it shows on a card and on a phone).
- `summary`: one sentence, what the task gets them.
- `area`: one of the areas in `guide.go` (`Areas`).
- `icon`: an icon of `console/src/lib/ui/icons.ts`.
- `page`: the console page where the task is done, if one (`/backups`, `/organization`, ...). The console offers it as the button that does the step.
- The file name is the section's slug, its address in the console (`/guide/<slug>`) and its id in the index: short, lowercase, hyphens.

## The body

The console renders it with the agents' prose marks, so use only these:

- paragraphs; `## ` subheadings to split a long section into steps or topics;
- lists with `- ` and numbered steps with `1. `;
- `**bold**` only for a label exactly as the console shows it (a button, a section, a field);
- `` `code` `` for values the admin copies (addresses, commands, names) and for API operations by their `operationId` (camelCase);
- console pages as `https://console.{{domain}}/<page>`: the console turns them into buttons that open the page.

No tables, no links, no images, no HTML. `{{domain}}` stands for the cell's domain. A section stays under 19,000 bytes; split a longer one.

`go test ./docs/guide` fails when a section names an operation the API does not have, a console page the console does not have, a bold label the console does not show, or an icon it does not know.
