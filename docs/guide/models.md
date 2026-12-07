---
title: "Choose the AI models"
summary: "Set which AI providers the agents and apps use, in which order, and what it means for your data."
area: Models and AI
icon: bolt
page: /organization
---

The cell's agents, and every app that uses AI, reach a language model only through the cell's own model gateway. You choose the providers behind it. Their keys stay in the cell: the console never shows a key again after you save it, and agents never see one. Everything about models is in Organization, `https://console.{{domain}}/organization`, in the sections **Models**, **Models in the cell**, **Keys from outside** and **Budget**. Only admins see and change them.

Until a provider is set, agent tasks wait. Nothing else breaks: apps, backups and updates do not need a model. A task that waits starts by itself once a provider works.

## Add a provider

1. Open Organization and find **Models**. Press **Set up** (or **Add provider** when one exists).
2. Enter a **Name**. It is short and lowercase (letters, digits and dashes, up to 24 characters). It is not `default` and does not start with `cell`. The name becomes the prefix of the provider's models: `anthropic/claude-opus-5-5`.
3. Choose the **Provider**: Anthropic, OpenAI-compatible (any service or server that speaks the OpenAI API, hosted or on your own hardware), or Open model in the cell (see Guide: Run open models in the cell).
4. For Anthropic, the **Address** is `https://api.anthropic.com` and can stay empty. For an OpenAI-compatible provider, enter its **Address** (for example `https://api.openai.com/v1`) and the **Model** it serves. For Anthropic the **Model** defaults to `claude-opus-5-5`.
5. Enter the **Key**. For Anthropic it is required. An OpenAI-compatible server on your own hardware may need none.
6. Press **Check and save**.

What the check does: the cell asks the provider for its list of models with your key, waiting at most 20 seconds. Only if that works does the provider change. A wrong key fails with a message such as "api.anthropic.com refused the key (401)", and a provider that is down fails with the status it answered. Nothing is saved on a failure, so you can fix the field and press the button again.

After a save the gateway takes the change within about a minute and starts anew. During that minute the console says the switch runs in the background: agents wait until it is done, while an app's own calls may still reach the old provider, or fail, until the model shows as running. A call that is in flight at that moment fails and is retried by the agents.

## Change or remove a provider

- **Change** on a provider opens it again. Leave **Key** empty to keep the saved key. The saved key stays only while the provider type and the address stay: if you point the provider at another address, you must enter the key again, so a key never travels to a place you did not give it to.
- **Remove** takes a provider out. The next one in the order serves the cell's model. With no provider left, agent tasks wait.
- A provider cannot change its type or address, and cannot be removed, while an agent has one of its models as its own model (see Guide: Work with the cell's agents). Give that agent another model first. The message names the agents.
- "the model providers changed meanwhile: open them again, and give a key again" means someone else saved at the same time. Open the provider again and repeat.

## The order and the fallback

Several providers serve in an order. The first one serves the cell's model, which is what agents and apps get when they ask for `default`. A new provider comes last.

Fallback: when providers are two or more, a provider that fails twice in a row (a server error, "too many requests" or no connection) pauses for one minute, and the next one in the order serves in its place. A single provider never pauses. The calls that fail before the pause start reach their caller as errors: agents retry them, an app sees them.

Open **Routing** to change how calls go, or use the up and down arrows beside a provider to move it earlier or later in the order; the gateway takes a new order within a minute. **Routing** has these fields:

- **Tokens per hour**: a limit for each agent and each app on its own, empty for none. A request that empties the allowance finishes; the next ones get "too many requests" until the hour refills it. This is the hard guard; money budgets are separate (see Guide: Set budgets for AI).
- **Model for long conversations**: as `provider/model`. A conversation of an agent that grows past about 100,000 tokens goes to this model instead, and the conversation is trimmed to what that model takes.
- **Tokens it takes**: the context window of that model. Required with it.

Without a model for long conversations, an agent past about 100,000 tokens drops its oldest tool outputs and goes on. With a budget that bounds agents, the long-conversation model needs a price like any other (see Guide: Set budgets for AI).

## Which model is used

- Agents and apps that ask for `default` get the cell's model: the first provider's model.
- Anyone can name a model of a provider as `provider/model`: an agent can run on one (an admin sets it in the agent's **Edit**, see Guide: Work with the cell's agents), a single task can ask for one with the model picker in the ask box (it shows once more than one model exists, as **Usual model** or a choice), and a key from outside can call one by name.
- A model the cell runs itself is `cell-` and its name.
- A task whose model belongs to a provider that was removed fails on its next call and says so.

## What reaches the provider

The text of the task: its messages, the files you attached, and what the agent reads while it works, for example an app's state, a log excerpt or a note. An app that uses AI sends what it sends. The cell adds nothing else, and never passwords or keys, which agents cannot read. Choose the provider with that in mind. The provider "Open model in the cell" keeps everything inside the cell. Speech input and reading aloud never reach a provider (see Guide: Run open models in the cell).

## Tokens per account

Under **Models**, a bar list shows the tokens each account used since the gateway last started: an agent (shown as `ops agent`), an app (its name) or a key from outside (shown as `laptop key`). The counts start again whenever the gateway restarts, which includes every provider change. Money spent this month is under **Budget**.

## Let an agent help

Say "use Anthropic for the agents" or "run an open model in the cell" in the ask box. The agent reads the current setting (`getModels`, `listCellModels`, `getModelRoom`) and proposes the change with `setModels` or `setCellModel`. A proposal never applies by itself: you approve it on the task, press **Approve and apply**, and enter the key there yourself. The agent never sees the key. It cannot change the order, remove a provider, set the token limit, make keys from outside or set budgets: those are yours, in Organization.

## When something goes wrong

- Tasks wait and say "Waiting for an agent": no provider is set, or the switch after a save still runs (wait a minute), or the model is an open model that still downloads, or the agent is paused (see Guide: Work with the cell's agents), or its budget is reached (see Guide: Set budgets for AI).
- "refused the key": the provider rejected it. Check the key and that it has access to the model.
- "budget: ... set its price under Budget first": while a budget bounds agents, every model that may answer needs a price. Set the price under **Budget**, then save the provider.
- A task that fails at once after a provider was removed: it was on a model of that provider. Ask again with another model.
