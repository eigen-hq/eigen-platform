> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Choose the AI models

Pick the AI provider the agents and apps use, its usual and its fast model, and know what it gets to see.

The agents need an AI model before they can work for you. You choose the provider behind it: a service such as Anthropic, or an open model the cell runs itself. Until there is one, you connect it wherever you ask an agent: write your question, choose where the answers come from right under it, and it is answered as soon as the AI is there. The same **Connect an AI** stands where an install or a page needs one. When a colleague asks, their question waits and the admins get one mail. Apps, backups and updates go on without an AI.

No key, but an assistant you pay for by the month? It can do the agents' work instead ([Let your own assistant do the agents' work](https://get.eigen-platform.com/docs/guide/duty.md)).

Before you start: you need an admin role and, for a hosted provider, a key from it.

## Get a key

A key is a long password a provider makes for a program. You make it once in your account there; it is shown only that one time. One key is enough: the cell looks what it can do and uses it for thinking, quick work, pictures and videos. You pay the provider for what your agents and apps use, so put some credit on the account first: without it the provider refuses every question.

- Anthropic: sign in at `https://platform.claude.com/keys/api-keys`, press "Create key", give it a name such as your company's, and copy it. Credit is under Billing.
- OpenAI: sign in at `https://platform.openai.com/api-keys` and press "Create new secret key".
- Mistral: sign in at `https://console.mistral.ai/api-keys` and press "Create new key".
- OpenRouter: sign in at `https://openrouter.ai/settings/keys` and press "Create API Key".

The first setup of a cell shows the same steps, with a button to each page. Paste the key there and press **Connect**: the cell picks the models itself, one for thinking and one for quick work, and tries the key with one short question to each. So you know right away whether the agents get an answer. **At most a month** is what everything that uses AI may spend, the agents and the apps: $50 unless you change it, and empty is no limit ([Set budgets for AI](https://get.eigen-platform.com/docs/guide/budget.md)). Once the key works the setup says that limit again, also when you left the AI for later and come back to it from the last page with **Do it now**.

## Add a provider

1. Open AI, `https://console.cell.example.com/ai`, under **Models by task** press **Change ›**, then **Add a provider**. In a new cell without any model, press **Connect a provider** there instead.
2. Under **Where do the answers come from?**, tap one: Anthropic, **Another provider**, or an open model in your cell (see [Run open models in the cell](https://get.eigen-platform.com/docs/guide/cell-models.md)).
3. For another provider, tap OpenAI, Mistral or OpenRouter. **Another** is any service that speaks the OpenAI API, also on your own hardware or an app of the cell that lets programs in: enter its **Address**, for example `https://ai.example.com/v1`.
4. Check the **Name**: it fills itself from the address, short and lowercase, such as `anthropic`. It is the start of its models' names: `anthropic/claude-sonnet-5-6`.
5. Enter the **Key**. Anthropic needs one; a server on your own hardware may need none.
6. Press **See its models**. The cell shows two models from the provider's own list, with their prices: the usual one, which does the **Thinking**, and a fast one for **Quick work**, which costs much less. Below them it says what else the key unlocks, such as **Pictures** and **Videos**.
7. Press **Use these models**, or pick others first. The cell asks each of the two one short question before it saves anything. A provider with models of many makers, such as a router, gets no suggestion: choose the usual one, and a fast one of the same maker follows.

Result: the provider shows in the list, with its logo and its place in the order. Within about a minute the agents can use it, and tasks that waited start by themselves.

## Usual and fast

Every provider can have two models. The usual one does the work of the agents: finding a cause, changing something, answering you. The fast one is for work that needs little thought, such as a title or sorting mail, at a fraction of the price.

- A provider without a fast model shows the one the cell suggests, such as `claude-haiku-5-5`: on AI, press **Change ›** under **Models by task**, then **Use it**. When it would save money, AI offers it to you by itself. Without one, the usual model does the fast work too, so nothing breaks.
- The agents stay on the usual model, because they diagnose and change things. You can give a single question the fast one in the ask box, an agent in its room on Agents ([Control what the agents may do](https://get.eigen-platform.com/docs/guide/crew.md)), and an app under **AI** on its page.
- Whoever asks for the fast model asks for `fast`, not for a model's name. Change the provider, and every app and agent gets the new provider's fast model without a change.

## One model per job

AI lists six jobs: **Thinking**, **Quick work**, **Pictures**, **Videos**, **Dictation** and **Reading aloud**. Each is on **Automatic**: your providers do it in their order, as far as they can. Dictation and reading aloud stay in your own cell and cost nothing. Leave it like that, or press a job and then **My choice**:

- One model: it does this job alone.
- **One after another**: the next one takes over when the one before it fails.
- **Share the work**: each gets the part you set, such as 70 and 30, and stands in for the others.

A job nobody can do says **Connect a provider**. Anthropic makes no pictures or videos; OpenAI makes pictures; OpenRouter has one key for models of many makers, for pictures and videos too.

Under **Pictures**, **Try it** draws one, and its price counts in the budget. The agents and your own assistant make pictures and videos when you ask them. Only you can open what you had made, and it is deleted after a week. Apps reach the same models ([Choose the models an app uses](https://get.eigen-platform.com/docs/guide/app-models.md)).

Another model for **Dictation** or **Reading aloud** is worth it when your machines have no room for the cell's own, or you want another voice. What people say, or what is read, then goes to that provider, also from your apps, and counts in the budget. **Your own cell** steps in when the provider fails, as long as it is in the list. Dictated words then come once you stop, not while you speak. Under **Reading aloud** you choose the **Voice**, and **Try it** lets you hear it. The voice is made by AI; some providers want you to tell the people who hear it.

A monthly plan for ChatGPT or Claude is no key: both allow their plans only in their own programs. Your own assistant can do the agents' work with it ([Let your own assistant do the agents' work](https://get.eigen-platform.com/docs/guide/duty.md)).

## What reaches the provider

When an agent works with a provider outside the cell, the provider receives:

- what is written in the task, and the files you attach;
- what the agent reads while it works, for example an app's state, a log excerpt or a note;
- what an app that uses AI sends it;
- for a picture or a video, its description and the pictures it goes by;
- recordings and the texts read aloud, only if you chose a provider for **Dictation** or **Reading aloud**.

The cell adds nothing else. Passwords and keys never reach a provider: agents cannot read them. To keep everything inside the cell, choose an open model in your cell. AI shows the two sides behind **What never goes outside**.

## Good to know

- Several providers serve in an order; a new one comes last. The first serves the cell's usual and fast model. Move one with the up and down arrows beside it. When one keeps failing, the next serves in its place.
- **Change** opens a provider again; leave **Key** empty to keep the saved key. **Remove** takes it out, and the next one in the order serves.
- Keys stay in the cell: the console never shows a key again, and agents never see one. Only admins see and change models.
- To cap what AI costs, see [Set budgets for AI](https://get.eigen-platform.com/docs/guide/budget.md).

Tip: you can ask the agents, for example "use Anthropic for the agents". The agent proposes the change; you enter the key there yourself and press **Yes, do it**.

## If it does not work

- **Waiting for an agent** on tasks: no provider works yet, the switch after a save still runs (wait a minute), an open model still downloads, the agent is paused (see [Ask the agents](https://get.eigen-platform.com/docs/guide/agents.md)), or its budget is reached (see [Set budgets for AI](https://get.eigen-platform.com/docs/guide/budget.md)).
- A new key is refused: the message says which it is and leads to the page in your account at the provider. Nothing was saved. The names below are OpenAI's; another provider goes by its own.
  - "OpenAI does not take this key": often a part is missing at the start or the end, or the key was deleted there. Make a new one, or copy yours once more.
  - "Your account at OpenAI has no credit": the key is right, but nobody answers there without credit, or once a spending limit you set there is reached. Add credit, wait a few minutes and try again.
  - "This key has too few rights": it was made for less than the agents need. Make one with all rights.
  - "OpenAI does not answer with" and a model: your account there cannot use this model, or it ended. Choose another one.
  - "OpenAI does not answer right now" or "has too much to do right now": the trouble is on their side and your key is not the reason. Try again in a few minutes.
  - "There is no AI at this address": compare the address you typed with the one the provider names. For most it ends in `/v1`.
- "The AI provider ... refuses the cell" on Start and in a mail: a provider that worked no longer takes the key, has no credit left for you, or no longer has the model. The text says which, and AI leads to what helps: a new key, credit in your account there, or another model. The agents' work waits, or the next provider in the order answers; it goes on by itself once this is solved.
- A provider cannot be changed or removed, and the message names agents: they run on one of its models. Give them another model first.
- The providers changed meanwhile: someone else saved at the same time. Open the provider again, give the key again and save.
- A task fails at once after a provider was removed: it ran on a model of that provider. Ask again with another model.

## Details

- **Name**: letters, digits and dashes, up to 24 characters, not `default` or `fast`, not starting with `cell`.
- The suggestions come from the provider's list, which the cell reads again once a day, and the release's price list: the newest model that can use tools in the price range of a usual one, and the newest of the same maker at no more than a quarter of its price.
- The check of a new key: the cell asks each of the two models one short question and lets it answer with a single token, at most 30 seconds long. That costs a tiny part of a cent. The list of models alone proves nothing: it comes for an account without credit too. A provider that says "too many requests" took the key, so it is saved. A server of your own that is still loading its model is saved once it shows its list. Nothing is saved on a failure.
- After a save, the model gateway starts anew within about a minute. Agents wait for it; an app's calls may reach the old provider, or fail, until the model shows as running.
- A provider pointed at another type or address needs its key again, so a key never travels where you did not give it.
- Fallback: with two or more providers, one that fails twice in a row (a server error, "too many requests", a key it refuses, no credit left, no connection or nine minutes without a word) pauses a minute while the next one serves. A single provider never pauses. Calls that failed before reach their caller: agents try again for a few minutes, then their tasks wait and go on by themselves once a provider answers, at the latest an hour after that; an app sees the error. Saving a provider has every waiting task try at once.
- **How calls go**, under the providers: **Tokens per hour** limits each agent and app on its own (empty: none); past it, calls get "too many requests" until the hour refills, and an agent waits for that. **Model for long conversations** (`provider/model`, with **Tokens it takes**, its context window) takes over an agent conversation past about 100,000 tokens; without one, the agent sums the conversation up for itself and goes on.
- Which model makes pictures or videos on **Automatic**: the first provider that has one, and the best known to the release in its list. A failing one rests a minute while the next one tries; a request the provider refuses for its content is not tried elsewhere. At most four are under way for one person, app or key.
- Model names: `default` does the thinking, `fast` the quick work: on **Automatic** the first provider's usual and fast model; `provider/model` any provider's model, `cell-` and a name a model the cell runs itself. An admin sets an agent's own model in its room on Agents; the ask box has a model picker once more than one model exists.
- The picture on AI draws this month's money from who asked to the model that answered. **All of them ›** under **Who uses it** opens **Who uses the models**: each agent, app and key from outside with its tokens over the last 30 days, and with its models and calls since the gateway last started when you open it; every provider change starts that count again. Which model answers each of an app's names: see [Choose the models an app uses](https://get.eigen-platform.com/docs/guide/app-models.md).
- Agents read the setting (`getModels`, `listCellModels`, `getModelRoom`) and propose `setModels` or `setCellModel`; a proposal never applies by itself. They name the models of a job with `setModelJob` and make pictures and videos with `makeMedia`. They cannot change the order, remove a provider, set the token limit, make keys or set budgets.
