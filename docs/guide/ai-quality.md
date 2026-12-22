---
title: "Look into and score the AI's answers"
summary: "See every answer of the cell's agents or of your own AI step by step, score them and compare versions, with Langfuse running in your cell."
area: AI models
order: 6
icon: search
page: /catalog
---

Langfuse shows how an AI came to an answer: each question, what the AI looked up, each call of a model with its cost, and what it said. You score answers, collect the telling ones and compare a new version with the old. The cell's own agents are in it from the start.

You need it when someone in your company builds or tunes AI. To see whether the agents help and what they cost, **How it went** on Agents is enough (Guide: Ask the agents).

Before you start: you need an admin role. Langfuse is one of the bigger apps, with about 2.5 GB of memory. The cell checks the room before it installs anything and tells you when it is short.

## Install it

1. Open the catalog, `https://console.{{domain}}/catalog`, choose Langfuse and install it. Or tell Ops "install Langfuse".
2. Wait a few minutes. The first start sets up its databases.
3. Open `https://langfuse.{{domain}}` and press **Sign in with your cell account**.

Result: you are in, with one project, "Cell agents". Within a few minutes it holds the agents' answers of the last 30 days, and each new one follows a minute or two after it is finished.

## Look at an answer

1. Open "Cell agents", then "Tracing".
2. Press an answer. On the left stand its steps, on the right what went into each and what came out.
3. Score it, or add it to a dataset to try the same question again later.

## Send your own AI's answers

1. In Langfuse make a project for it, and in its settings an API key.
2. Give your program the key and the address `https://langfuse.{{domain}}`. Langfuse has libraries for Python and JavaScript, and takes OpenTelemetry from everything else.

## If it does not work

- "Cell agents" stays empty: the agents have finished nothing in the last 30 days, or Langfuse is not ready yet. Its page in the console says how it is. What it missed arrives once it runs.
- A task shows without its words: it was a private one. Langfuse gets its times and its cost, nothing of what was said.
- Langfuse says it cannot reach a model of a provider: it reaches nothing outside the cell. For answers scored by a model, make a key (Guide: Let outside tools use the cell's models) and enter it in Langfuse with the address `https://models.{{domain}}/v1`.

## Details

- Whoever may open Langfuse reads what people and the agents write to each other, and is an admin of it. So only the cell's admins get in until you open it to more (Guide: Choose who can open an app).
- Everything stays in the cell: the answers, the scores, and Langfuse's own usage reports, which are off. One picture in its side bar, a star counter, comes from img.shields.io into your browser; the cross on that card takes it away.
- Some of Langfuse's features need a license from its maker and stay off.
