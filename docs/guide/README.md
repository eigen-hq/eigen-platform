# The guide

The guide for the people who run a cell (E-406, E-412, E-427). Each `.md` file here except this one is a page. The release embeds them; the API fills in the cell's domain, serves them at `GET /v0/guide` for the console's Guide, its **How it works** help and the agents' Guide answers, and writes them into the context index, where the cell's agents and people's own assistants find them (`searchContext`). The public docs show the same pages (`docs/site`, E-1850), with `cell.example.com` for the domain until the reader types theirs. A change to what people do updates its page in the same commit (`CLAUDE.md`).

## Who reads it

An IT admin of a small company who is often not technical (E-404): someone from HR, marketing or the front office. They read a page when they want one thing done, scan it, and leave. The agents and assistants answering them read the same text. Write for the admin: their goal first, plain words, short sentences, one task per page. Describe only what runs today, from the code, `docs/status.md` and `docs/decisions.md`; never what is planned.

Good service is not only efficient, it is delightful (`CLAUDE.md`). Write as a kind colleague who knows the answer, not as a manual: name a thing as the admin would call it first and the technical word after, say what they gain, reassure them where a step looks risky, and when something fails, say what happened without blame and what happens next.

## Four kinds of page

The guide follows Diataxis: each page is one kind, and its area says which.

| Area | Kind | What it is |
|---|---|---|
| Get started | Start path | What a new admin does once, in order. Its page `start` lists the steps; the console ticks each one this cell has done. |
| How it works | Concept | Why and how something works, in plain words, with a picture where it helps. No steps. |
| People and sign-in, Apps, Data and backups, Machines and health, Mail, AI models, Agents and changes | Task | One thing the admin wants done: steps, the result, what to do when it fails. No theory beyond a sentence; link the concept. |
| Reference | Reference | Facts to look up: the cell's addresses, the words the console uses. |

A page that grows past one task splits into two. A visible part (before `## If it does not work` and `## Details`) of more than about 2,500 bytes is a sign it covers too much.

## Front matter

```
---
title: "Set where backups go"
summary: "Choose a place outside the cell for the copies of your apps, so you can restore data."
area: Data and backups
order: 1
icon: backups
page: /backups
picture: backup
---
```

- `title`: a task starts with a verb, in the admin's words ("Add a person", not "People management"); a concept names the question it answers ("How changes happen"). Short: it shows in the menu and on a phone. Other pages name it exactly, so a new title updates them.
- `summary`: one sentence, what the page gets them.
- `area`: one of `Areas` in `guide.go`.
- `order`: the page's place in its area, from 1. The menu, the previous and next page and the start path follow it.
- `icon`: an icon of `console/src/lib/ui/icons.ts`.
- `page`: the console page where the task is done, if one (`/backups`, `/team`, ...). The console offers it as the button that does the step.
- On the public site, what comes first is what people see: a step or paragraph shows its first sentences and those that name a **label**, the rest opens (`docs/site/pages.mjs`). So say what to do first and why after it. The picture of the console beside the first steps comes by itself, from the step that names `https://console.{{domain}}/...`.
- `picture`: optional, a diagram the console draws above the body: `cell`, `change`, `backup` or `roles` (`console/src/pages/guide/Picture.svelte`). Explain the same in words: agents and assistants never see it.
- The file name is the page's slug: its address in the console (`/guide/<slug>`), its id in the index, and what the console's links into the guide (`href="/guide/<slug>"`) name. Short, lowercase, hyphens. Keep a slug when a page changes: the console's links and the tests name it.

## A task page

```
One or two sentences: what this gets you, and when you need it.

Before you start: what you need at hand (a key, a domain, an admin role).

## Set the target

1. Under Backups, press **Set a target**.
2. ...

Result: what the admin sees when it worked.

## Good to know

- Short facts that change what they do.

## If it does not work

- **Failed, nothing changed**: the cause in plain words, and what to do.

## Details

What scripts, agents and technical readers need: API operations, limits, timings, commands.
```

- Lead with the goal, not with how the platform works. A concept the reader needs is one sentence and a link to its page (Guide: How backups keep your data safe).
- Steps: one action per numbered step, the console label in bold, this cell's values in backticks. A step that waits says how long.
- `## If it does not work`: one item per symptom, as the console shows it, with what to do.
- `## Details` is collapsed in the console and read in full by agents. API operations and numbers nobody needs to act go there.
- Leave out what does not change what the reader does. Never a wall of text ([voice.md](../voice.md)): one or two sentences for a step, a paragraph or an item; more is a sign that something belongs under `## Details`.

## Marks

The console and the agents read the same text, so every mark is plain Markdown that reads well raw:

- paragraphs; `## ` subheadings (each is an entry of the page's contents and an anchor `/guide/<slug>#<heading>`);
- lists with `- ` and numbered steps with `1. `;
- a paragraph that starts with `Note: `, `Tip: `, `Warning: ` (only for what cannot be undone), `Before you start: ` or `Result: ` is drawn as a callout;
- `## If it does not work` is drawn as a list of problems, `## Details` closed;
- on the start path, a step that starts with `Guide: <title>` is drawn as that page with a tick when this cell has done it;
- `**bold**` only for a label exactly as the console shows it (a button, a section, a field);
- `` `code` `` for values the admin copies (addresses, commands, names) and for API operations by their `operationId` (camelCase);
- console pages as `https://console.{{domain}}/<page>`: the console turns them into buttons that open the page;
- another page as `Guide: <its exact title>`: the console links it.

No tables, no links, no images, no HTML. `{{domain}}` stands for the cell's domain. A page stays under 19,000 bytes, its German one under 24,000, and both far below in practice.

`go test ./docs/guide` fails when a page names an operation the API does not have, a console page the console does not have, a bold label the console does not show, an icon or picture it does not know, or a title of the guide that does not exist, and when a **How it works** button names a page the guide does not have.

## In German

`de/<slug>.md` says the same in German (E-1620). The console, the search and the agents' answers take the page in the language of who reads it.

- You changed an English page: bring the change over into the German one in the same commit, then run `go run ./docs/guide/follow <slug>`. It notes in `english:` which state of the English page the German one follows; `make check` fails while the two differ, and names the pages.
- Front matter holds only `title`, `summary` and `english`. Area, order, icon, page and picture come from the English page.
- Tone and words: `console/i18n/README.md`. Translate what a paragraph means, not its sentences. Headings, steps, list items and commands stay the same in number and order, and so do the pages it names.
- Labels are the German ones of the console, exactly: look them up in `console/i18n/de`. `…` with a space on both sides stands for what the console fills in: **Auf … aktualisieren**.
- The marks are `Hinweis: `, `Tipp: `, `Achtung: `, `Bevor du anfängst: `, `Ergebnis: `, `## Wenn es nicht klappt`, `## Details` and `Anleitung: <title>`. The console knows them from `console/i18n/de/lib/guidemarks.ts`.
