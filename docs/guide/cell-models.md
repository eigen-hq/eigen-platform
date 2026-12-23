---
title: "Run open models in the cell"
summary: "Let the cell run an open AI model on its own machines, so nothing you ask it leaves the cell."
area: AI models
order: 2
icon: spark
page: /ai
---

An open model is an AI model whose file is free to download. The cell can run one on its own machines: nothing you ask it leaves the cell, it needs no key, and it costs nothing in a budget. It answers slower than a provider, so it suits private data, simple questions and apps that need a model of their own.

## Turn on the ready-made open model

1. Open AI, `https://console.{{domain}}/ai`, under **Which brain works for what** press **Change ›**, then **Add a provider**. In a new cell without any model, press **Run one at home** there instead.
2. Under **Where do the answers come from?**, tap the open model in your cell. There is no address, model or key to enter.
3. Press **Save**.

Result: the cell downloads the model and starts it. The first start takes a while, and agents wait until the model answers. Then it serves in the order of providers like any other (see Guide: Choose the AI models).

## Run a model of your own

On AI, press **Your models ›** beside **What never leaves the house**; while the cell runs none, **Run one at home ›** under **Which brain works for what** leads there too. Here you can run another model file, or several copies.

1. Press **Add a model**.
2. Enter a **Name**, for example `qwen`. Apps and agents ask for it as `cell-qwen`.
3. Enter the **GGUF file**: the https address of the model file, pinned to a commit so the cell always downloads the same bytes.
4. Set **Memory per copy**, for example 8 GB: the size of the file plus a few GB.
5. Set **Copies**. Each copy answers one request at a time, so more copies answer more at once.
6. Look at **Where a copy fits now**: a row of lights for each machine, with how many copies fit.
7. Press **Add**.

Result: the model's row shows, for example, "1 of 2 copies answering", and who uses it, such as "for app wiki, ops agent".

## Good to know

- An admin lets an agent run on the model in the agent's room on Agents (see Guide: Control what the agents may do), and a single task can pick it in the ask box. An outside tool reaches it with a key (see Guide: Let outside tools use the cell's models).
- **Change** on a model changes its file, memory and copies. `0` copies stops it and keeps it listed. **Remove the model** in the same form deletes it and its file; whatever still uses it fails until it names another model.
- A model that **Finds your documents** is the small one that lets the search find by meaning. It answers no questions, and **Knowledge** on its card takes you to where you change it (see Guide: Share knowledge with people and agents).
- Speech input (the microphone in the ask box) and **Read aloud** run on small models in the cell, never at a provider. They are off until you switch them on under Machines or pick them in the first setup, or an app needs them; then they run while a machine has room for them (Guide: Add a machine).

Tip: ask the agents "run an open model in the cell". The agent proposes it with **Where a copy fits now**, and you press **Yes, apply it**.

## If it does not work

- Agents wait after you turned on the open model: it still downloads. Wait.
- **No machine has room for a copy now**, or only some copies fit: nothing is refused for lack of hardware: the other copies wait, and the row says why, such as the memory a copy needs against the most any machine has free. Add a machine (see Guide: Add a machine), or lower the memory or the copies.
- A task with images or PDFs fails on the ready-made model: it cannot see them. If the cell has another provider, pick its model for that task in the ask box.
- An app or agent fails on a `cell-` model: nothing runs that model, and it never falls back to a hosted provider. Name another model, or run it under **Models in your cell**.
- The microphone does not show: the browser cannot record.
- The microphone says that voice input is off: nobody asked for it yet, or an admin switched it off. An admin presses **Switch it on** right there, or **Switch on** under Machines; anyone else asks an admin.
- The microphone says that voice input waits for memory: no machine has room for it, so it waits instead of taking it from an app. It starts by itself once there is room. Machines says how much it needs, and lets you turn it on anyway or go without it (Guide: Add a machine). Type your question meanwhile. **Read aloud** works the same way.
- **Read aloud** takes a moment, or the voice does not answer: the first reading after a restart downloads the voices again, which needs outbound internet. The task page shows the error.

## Details

- The ready-made model is `cell-qwen3-4b-instruct-2507` (Qwen3 4B Instruct, a 2.5 GB file at a reduced precision), run with llama.cpp on the processors. It needs about 5 GB of memory on a machine and takes a context of about 32,000 tokens. One task at a time, others queue, and a long agent conversation can take minutes to read. Its provider name is `open` unless you give another, and it may be in the provider list once. Agents can run on it with no other provider. Its file stays on a volume of its own, so a later switch back starts at once.
- **Name**: lowercase letters, digits and dashes, starting with a letter, at most 40 characters. **GGUF file**: up to 2048 characters, such as `https://huggingface.co/<repo>/resolve/<commit>/<file>.gguf`. **Copies**: 1 by default. **Storage** (new models only): room for the file, 8 GB by default. Sizes read as you write them (8 GB, 512 MB) or as Kubernetes writes them (8Gi); a GB here is a GiB. Name and storage are fixed after the first save.
- **Memory for more** shows each machine as a row of lights: what the software on it asks for against what it offers, and "takes no new copies" on a machine that is not ready or paused. What counts is what a machine offers minus what the software on it asks for, not the memory in use; the cell reads it about every 30 seconds.
- Before **Remove the model** deletes, the form names who asks for the model. **Remove** confirms, **Keep** cancels.
- An app asks for a model in its manifest under `needs.models` as `cell-<name>`, with a gateway key of its own; its calls count under its name. A hosted provider's model may not take a `cell-` name.
- Agents check `listCellModels` and `getModelRoom`, then propose `setCellModel`. Removing a model is yours, in the console.
- Speech input: the browser records up to five minutes; the words appear while you speak, and you edit them before you send. NVIDIA Parakeet writes them down and finds the language itself (25 European languages). The recording is not kept, and one over 25 MB is refused. This model holds about 1 GB of memory, more while it writes down a long recording; on a server of 8 GB without a second machine it finds no room, and waits.
- **Read aloud**: on a finished task, for admins, up to 5000 characters, with a German voice for German text and an English one for the rest. The text goes to no provider and is not kept. The voices download from the internet the first time and after each restart of the voice service.
