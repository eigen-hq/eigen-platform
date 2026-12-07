---
title: "Run open models in the cell"
summary: "Let the cell run an open AI model on its own machines, so nothing leaves the cell, and know what speech input and reading aloud need."
area: Models and AI
icon: spark
page: /organization
---

An open model is an AI model whose file is free to download. The cell can run one on its own machines with llama.cpp, a program for that. Nothing you ask it leaves the cell, it needs no key, and its tokens cost nothing in a budget. The price: it runs on the machines' processors, so it answers slower than a provider and handles one request at a time per copy. It suits private data, simple questions and apps that need a model of their own.

Two ways to have one, both under Organization, `https://console.{{domain}}/organization`:

- The ready-made open model as a provider, under **Models** (the simple way).
- Models you choose yourself, under **Models in the cell**.

## The ready-made open model

1. Under **Models**, press **Add provider** (or **Set up**).
2. Choose the provider **Open model in the cell**. There is no address, model or key to enter; the name is `open` unless you give another.
3. Press **Save**.

The cell then starts the model `cell-qwen3-4b-instruct-2507` (Qwen3 4B Instruct, a 2.5 GB file at a reduced precision). The first start downloads it, which takes a while, and keeps it on a volume of its own so a later switch back starts at once. Agents wait until the model answers. It needs about 5 GB of memory on a machine, and works with a context of about 32,000 tokens. Limits to know: one task at a time (others queue), a long agent conversation can take minutes to read on a processor, and images or PDFs in a task fail because it cannot see them. The open model may exist once in the provider list. It takes part in the order like any provider (see Guide: Choose the AI models), and agents can run on it with no other provider set.

## Your own models

Use **Models in the cell** for another file, or several copies.

1. Press **Add a model**.
2. **Name**: lowercase letters, digits and dashes, starting with a letter, at most 40 characters. Apps and agents ask for it as `cell-` and the name, for example `cell-qwen`.
3. **GGUF file**: the https address of a model file in the GGUF format, pinned to a commit, for example `https://huggingface.co/<repo>/resolve/<commit>/<file>.gguf`. Up to 2048 characters. Pinning means the cell always downloads the same bytes.
4. **Memory per copy**: what a copy needs for the file and its working context, for example `8Gi`. A rule of thumb: the size of the file plus a few GB.
5. **Copies**: how many run, default 1. Each copy answers one request at a time, so more copies mean more requests at once. `0` stops the model and keeps it listed.
6. **Storage** (new models only): room for the downloaded file, default `8Gi`. It stays as made.
7. Press **Add**.

While you type memory and copies, the drawer shows **Where a copy fits now**: a bar for each machine with its free memory and how many copies of that size fit. When fewer fit than you ask for, the others wait until a machine has room; the line says "3 of 4 copies fit now" or "No machine has room for a copy now". Nothing is refused for lack of hardware: a copy that no machine can take waits and says why in the model's row, for example the memory a copy needs against the most any open machine has free. Add a machine (see Guide: Machines: add, describe, remove) or lower the memory or copies, and it starts.

## Read the list

Each model shows its name, a line such as "1 of 2 copies answering", "stopped" or the reason a copy waits, the memory each copy takes, and who uses it: "used by app wiki, ops agent" or "unused". The section **Memory for copies** shows each machine's memory as a bar: what its pods ask for against what it offers, the free part, and a tag "takes no new copies" for a machine that is not open (not ready or paused for work).

The number that counts is what the machine offers to pods minus what its pods ask for, not the memory in use. The cell reads it about every 30 seconds.

## Change or remove

- **Change** on a model opens the form. Name and storage are fixed after the first save; you can change the file, the memory and the copies. 
- **Remove the model** in that form removes it and the downloaded file, even when apps or agents still ask for it. The drawer first names who asks for it: their calls fail until they name another model. Press **Remove** to confirm, **Keep** to cancel.

## Who uses a model

- An app asks for it in its manifest under `needs.models` as `cell-<name>`. The app then reaches the gateway with a key of its own and its calls count under the app's name.
- An agent runs on it when an admin gives the agent the model under **Edit** (see Guide: Work with the cell's agents), and a single task can ask for it with the model picker in the ask box.
- A client outside the cell reaches it with a key (see Guide: Let outside tools use the cell's models).

A model name starting with `cell-` that nothing runs fails in the gateway; it never falls back to a hosted provider. A hosted provider's model may not take such a name.

## Let an agent help

Ask "run an open model in the cell" or "add this model file". The agent checks `listCellModels` and `getModelRoom`, then proposes `setCellModel`. The proposal shows on the task with **Where a copy fits now**. You press **Approve and apply**. There is no key to enter. Removing a model is yours, in the console.

## Speech input and reading aloud

Two small models also run in the cell, always, and no provider ever hears them:

- Speech input. In the ask box, press the microphone and speak. The browser records up to five minutes. The words appear in the box while you speak and you can edit them before you press **Hand off**. The cell writes them down with NVIDIA Parakeet, which finds the language by itself (25 European languages). The recording is not kept. The microphone shows only in a browser that can record. A recording larger than 25 MB is refused. This model is why a cell needs at least 6 GB of memory.
- Reading aloud. On a finished task, an admin presses **Read aloud** and the cell speaks the answer, up to 5000 characters, with a German voice for German text and an English voice for the rest. The text goes to no provider and is not kept. The voices are downloaded from the internet the first time they are used and again after each restart of the voice service, so the first reading after a restart takes a moment, and the cell needs outbound internet for it. If the voice does not answer, the task page shows the error.
