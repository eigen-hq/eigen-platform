---
title: "Choose the AI models"
summary: "Pick the AI provider the agents and apps use, and know what it gets to see."
area: AI models
order: 1
icon: bolt
page: /organization
---

The agents need an AI model before they can work for you. You choose the provider behind it: a service such as Anthropic, or an open model the cell runs itself. Until one works, agent tasks wait; apps, backups and updates go on without one.

Before you start: you need an admin role and, for a hosted provider, a key from it.

## Add a provider

1. Open Organization, `https://console.{{domain}}/organization`, and under **Models** press **Set up** (or **Add provider** when one exists).
2. Enter a **Name**, short and lowercase, such as `anthropic`. It is the start of its models' names: `anthropic/claude-opus-5-5`.
3. Choose the **Provider**: Anthropic, OpenAI-compatible (any service that speaks the OpenAI API, also on your own hardware), or **Open model in the cell** (see Guide: Run open models in the cell).
4. For OpenAI-compatible, enter its **Address**, for example `https://api.openai.com/v1`, and the **Model** it serves. For Anthropic, both can stay empty: the model is then `claude-opus-5-5`.
5. Enter the **Key**. Anthropic needs one; a server on your own hardware may need none.
6. Press **Check and save**. The cell tries the key with the provider and saves only if that works.

Result: the provider shows under **Models**. Within about a minute the agents can use it, and tasks that waited start by themselves.

## What reaches the provider

When an agent works with a provider outside the cell, the provider receives:

- what is written in the task, and the files you attach;
- what the agent reads while it works, for example an app's state, a log excerpt or a note;
- what an app that uses AI sends it.

The cell adds nothing else. Passwords and keys never reach a provider: agents cannot read them. To keep everything inside the cell, choose **Open model in the cell**. Speech input and reading aloud never reach a provider.

## Good to know

- Several providers serve in an order; a new one comes last. The first serves the cell's model. Move one with the up and down arrows beside it. When one keeps failing, the next serves in its place.
- **Change** opens a provider again; leave **Key** empty to keep the saved key. **Remove** takes it out, and the next one in the order serves.
- Keys stay in the cell: the console never shows a key again, and agents never see one. Only admins see and change models.
- To cap what AI costs, see Guide: Set budgets for AI.

Tip: you can ask the agents, for example "use Anthropic for the agents". The agent proposes the change; you press **Approve and apply** and enter the key there yourself.

## If it does not work

- **Waiting for an agent** on tasks: no provider works yet, the switch after a save still runs (wait a minute), an open model still downloads, the agent is paused (see Guide: Ask the agents), or its budget is reached (see Guide: Set budgets for AI).
- "refused the key", for example "api.anthropic.com refused the key (401)": check the key and that it may use the model, then press **Check and save** again. Nothing was saved.
- A save fails with "set its price under Budget first": while a budget bounds agents, every model that may answer needs a price. Set it under **Budget**, then save the provider.
- A provider cannot be changed or removed, and the message names agents: they run on one of its models. Give them another model first.
- "the model providers changed meanwhile": someone else saved at the same time. Open the provider again, give the key again and save.
- A task fails at once after a provider was removed: it ran on a model of that provider. Ask again with another model.

## Details

- **Name**: letters, digits and dashes, up to 24 characters, not `default`, not starting with `cell`.
- The check asks the provider for its list of models with your key, at most 20 seconds. A provider that is down fails with the status it answered. Nothing is saved on a failure.
- After a save, the model gateway starts anew within about a minute. Agents wait for it; an app's calls may reach the old provider, or fail, until the model shows as running.
- A provider pointed at another type or address needs its key again, so a key never travels where you did not give it.
- Fallback: with two or more providers, one that fails twice in a row (a server error, "too many requests" or no connection) pauses a minute while the next one serves. A single provider never pauses. Calls that failed before reach their caller: agents retry, an app sees the error.
- **Routing**: **Tokens per hour** limits each agent and app on its own (empty: none); past it, calls get "too many requests" until the hour refills. **Model for long conversations** (`provider/model`, with **Tokens it takes**, its context window) takes over an agent conversation past about 100,000 tokens; without one, the agent drops its oldest tool outputs. Under a budget it needs a price too.
- Model names: `default` is the first provider's model, `provider/model` any provider's model, `cell-` and a name a model the cell runs itself. An admin sets an agent's own model in its **Edit**; the ask box has a model picker once more than one model exists.
- Under **Models**, a bar list shows the tokens of each agent (`ops agent`), app (its name) and key from outside (`laptop key`) since the gateway last started, each opening to its models with their calls; every provider change starts the count again. Which model answers each of an app's names: see Guide: Choose the models an app uses.
- Agents read the setting (`getModels`, `listCellModels`, `getModelRoom`) and propose `setModels` or `setCellModel`; a proposal never applies by itself. They cannot change the order, remove a provider, set the token limit, make keys or set budgets.
