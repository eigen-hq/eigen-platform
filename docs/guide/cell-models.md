> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Run open models in the cell

Let the cell run an open AI model on its own machines, so nothing you ask it leaves the cell.

An open model is an AI model whose file is free to download, such as Gemma or Qwen. The cell can run one on its own machines: nothing you ask it leaves the cell, it needs no key, and it costs nothing in a budget. It knows less than a provider's model and answers slower, so it suits private data, simple questions and apps that need a model of their own. The platform's own agents work with it too, but without a graphics card they need minutes for an answer, and with a small model they get more wrong. Where they should repair and set things up for you, a provider is the better choice.

## Let an open model answer everything

1. Open AI, `https://console.cell.example.com/ai`, under **Models by task** press **Change ›**, then **Add a provider**. The first setup asks the same question.
2. Under **Where do the answers come from?**, tap **Your own cell**.
3. Take the model marked **Recommended**: the best one your machines have room for now. Each says what it is good for, how much memory it needs and whether it fits.
4. Press **Save**.

Result: the cell downloads the model once and starts it, which takes some minutes. Agents and apps wait until it answers. With another provider there too, the order under **Models by task** says which answers first.

## Run one beside your provider

On AI, press **Your models ›** beside **What never goes outside**; while the cell runs none, **Run one at home ›** leads there too.

1. Press **Add a model** and pick one.
2. For a model that is not in the list, press **Another model, by its link** and paste the address of its page on Hugging Face, or of a GGUF file anywhere else. The cell finds the file that runs on your machines and works out the memory.
3. Press **Add**.

Result: the model's row says **Starting**, then **Answers**. Apps and agents can ask for it by its name with `cell-` in front, for example `cell-gemma-4-e4b`. **Let it answer everything** makes it the one that answers every agent and app that names no other.

## Good to know

- An admin lets an agent run on the model in the agent's room on Agents (see [Control what the agents may do](https://get.eigen-platform.com/docs/guide/crew.md)), and a single task can pick it in the ask box. An outside tool reaches it with a key (see [Let outside tools use the cell's models](https://get.eigen-platform.com/docs/guide/model-keys.md)).
- **Change** on a model changes its memory, its copies and its file. Each copy answers one request at a time, so more copies answer more at once, and **Where a copy fits now** shows how many fit. `0` copies stops it and keeps it listed. **Remove the model** in the same form deletes it and its file; whatever still asks for it by name fails until it names another. The model that answers everything can go only once another one does.
- A model that **Finds your documents** is the small one that lets the search find by meaning. It answers no questions, and **Knowledge** on its card takes you to where you change it (see [Share knowledge with people and agents](https://get.eigen-platform.com/docs/guide/knowledge.md)).
- Speech input (the microphone in the ask box) and **Read aloud** run on small models in the cell, unless you chose a provider for them ([Choose the AI models](https://get.eigen-platform.com/docs/guide/models.md)). They are off until you turn them on under Machines or pick them in the first setup, or an app needs them; then they run while a machine has room for them ([Add a machine](https://get.eigen-platform.com/docs/guide/machines.md)).

Tip: ask the agents "run an open model in the cell". The agent proposes it with **Where a copy fits now**, and you press **Yes, do it**.

## If it does not work

- Agents wait after you turned on an open model: it still downloads. Wait.
- **No room now** beside a model: take a smaller one, or press **Add a machine** (see [Add a machine](https://get.eigen-platform.com/docs/guide/machines.md)). Nothing is refused for lack of hardware: a model you add anyway waits, its row says what it lacks, and it starts by itself once there is room.
- **Stopped by itself**: the row says why, such as too little memory, a link that leads nowhere, or a model that is newer than what the cell can run, and what helps.
- A link is not found: it has to lead to the page of one model, which everyone may open without an account. If there is no file your machines can run, look for the same model with GGUF in its name.
- A task with images or PDFs fails on an open model: it cannot see them. If the cell has another provider, pick its model for that task in the ask box.
- An app or agent fails on a `cell-` model: nothing runs that model, and it never falls back to a hosted provider. Name another model, or run it under **Models in your cell**.
- The microphone does not show: the browser cannot record.
- The microphone says that voice input is off: nobody asked for it yet, or an admin switched it off. An admin presses **Turn it on** right there, or **Turn on** under Machines; anyone else asks an admin.
- The microphone says that voice input waits for memory: no machine has room for it, so it waits instead of taking it from an app. It starts by itself once there is room. Machines says how much it needs, and lets you turn it on anyway or go without it ([Add a machine](https://get.eigen-platform.com/docs/guide/machines.md)). Type your question meanwhile. **Read aloud** works the same way.
- **Read aloud** takes a moment, or the voice does not answer: the first reading after a restart downloads the voices again, which needs outbound internet. The task page shows the error.

## Details

- The list, best first: Gemma 4 26B (16 GB of memory, 14 GB to download), Gemma 4 E4B (6 and 5 GB), Qwen 3.5 4B (5 and 3 GB), Gemma 4 E2B (4 and 3 GB) and Qwen 3.5 2B (3 and 1 GB), all under Apache-2.0. Each was tried on four processor cores without a graphics card, in German and with a tool; there they wrote about 4 to 18 words a second. The agents read about 12,000 tokens before their first answer, which takes from half a minute to several minutes; what follows in the same conversation goes faster.
- They run with llama.cpp on the processors, with room for about 32,000 tokens at a time, and answer without thinking to themselves first. Graphics cards are not used yet.
- A model that no list names runs untried: the cell takes its file at about 4 bits, pins it to the version of today and plans its memory as the file and a quarter more plus 1 GB. **Memory per copy** under **Change** corrects that. Files up to 2048 characters of address; a name has at most 40 lowercase letters, digits and dashes. Sizes read as you write them (8 GB, 512 MB) or as Kubernetes writes them (8Gi); a GB here is a GiB.
- **Memory for more** shows each machine as a bar: what the software on it asks for against what it offers, and "takes no new copies" on a machine that is not ready or paused. What counts is what a machine offers minus what the software on it asks for, not the memory in use; the cell reads it about every 30 seconds.
- Before **Remove the model** deletes, the form names who asks for the model. **Remove** confirms, **Keep** cancels.
- An app asks for a model in its manifest under `needs.models` as `cell-<name>`, with a gateway key of its own; its calls count under its name. A hosted provider's model may not take a `cell-` name.
- Agents and your own assistant see the list with `listOpenModels` (with `link`, any other model), check `listCellModels` and `getModelRoom`, then propose `setCellModel`, or `setModels` for the one that answers everything. Removing a model is yours, in the console.
- Speech input: the browser records up to five minutes; the words appear while you speak, and you edit them before you send. NVIDIA Parakeet writes them down and finds the language itself (25 European languages). The recording is not kept, and one over 25 MB is refused. This model holds about 1 GB of memory, more while it writes down a long recording; on a server of 8 GB without a second machine it finds no room, and waits.
- **Read aloud**: on a finished task, for admins, up to 5000 characters, with a German voice for German text and an English one for the rest. The text is not kept. The voices download from the internet the first time and after each restart of the voice service.
