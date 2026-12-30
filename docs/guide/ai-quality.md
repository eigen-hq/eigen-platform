> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Look into and score the AI's answers

See every answer of the cell's agents or of your own AI step by step, score them and compare versions, with Langfuse running in your cell.

Langfuse shows how an AI came to an answer: each question, what the AI looked up, each call of a model with its cost, and what it said. You score answers, collect the telling ones and compare a new version with the old. The cell's own agents are in it from the start.

You need it when someone in your company builds or tunes AI. To see whether the agents help and what they cost, **How it went** on Agents is enough ([Ask the agents](https://get.eigen-platform.com/docs/guide/agents.md)).

Before you start: you need an admin role. Langfuse is one of the bigger apps, with about 2.5 GB of memory. The cell checks the room before it installs anything and tells you when it is short.

## Install it

1. Open the catalog, `https://console.cell.example.com/catalog`, choose Langfuse and install it. Or tell Ops "install Langfuse".
2. Wait a few minutes. The first start sets up its databases.
3. Open `https://langfuse.cell.example.com` and press **Sign in with your cell account**.

Result: you are in, with one project, "AI in this cell". Within a few minutes it holds the agents' answers of the last 30 days, and each new one follows a minute or two after it is finished.

## Look at an answer

1. Open "AI in this cell", then "Tracing".
2. Press an answer. On the left stand its steps, on the right what went into each and what came out.
3. Score it, or add it to a dataset to try the same question again later.

## See what an app asks its AI

For a company app that uses the cell's models, such as Paperless. Nothing changes in the app.

1. Open Apps, `https://console.cell.example.com/apps`, open the app and press **AI** under **How it is set up**.
2. Under **See what it is asked**, press **Show them**. Or tell Ops "show me in Langfuse what Paperless asks its AI".

Result: each question and answer is in "AI in this cell" a few seconds after it, under the app's name, with its model, its tokens and how long it took. **Stop showing them** ends it; what is there stays.

Whoever may open Langfuse can then read what people write to that app's AI. Let those people know first.

## Send the answers of any other AI

Langfuse is yours to use for any program, also one that has nothing to do with the cell: with your own key at OpenAI, Anthropic or any other provider, on your laptop, on another server or as a company app in the cell.

1. In Langfuse make a project of its own for it, so it stays apart from the cell's.
2. In the project's settings choose "API Keys", then "Create new API keys". Take "Application" under Permissions: that key can send, and reads nobody's answers.
3. Copy the three lines Langfuse shows into your program's settings: the secret key, the public key and the address `https://langfuse.cell.example.com`.
4. Add Langfuse to the program. It has libraries for Python and JavaScript. Anything else sends OpenTelemetry to `https://langfuse.cell.example.com/api/public/otel`.

The program needs no cell account for this, the key is enough. An AI you only use on its maker's website, such as a chat subscription, has no program that could send; it needs an API key or a tool that sends traces.

## If it does not work

- The page AI in this cell in Langfuse stays empty: the agents have finished nothing in the last 30 days, or Langfuse is not ready yet. Its page in the console says how it is. What it missed arrives once it runs.
- A task shows without its words: it was a private one. Langfuse gets its times and its cost, nothing of what was said.
- Langfuse says it cannot reach a model of a provider: it reaches nothing outside the cell. For answers scored by a model, make a key ([Let outside tools use the cell's models](https://get.eigen-platform.com/docs/guide/model-keys.md)) and enter it in Langfuse with the address `https://models.cell.example.com/v1`.

- An app's answers do not come: it calls a provider with a key of its own, not the cell's models. Then the app sends them itself, see above.
- Some of an app's answers are missing: Langfuse was off or restarting then. The agents' answers are sent again, an app's are not.
- A person's own app in the cell cannot send to Langfuse: such apps reach no other app. As a company app it can.

## Details

- Whoever may open Langfuse reads what people and the agents write to each other, and is an admin of it. So only the cell's admins get in until you open it to more ([Choose who can open an app](https://get.eigen-platform.com/docs/guide/access.md)).
- What an app sends to its models is read at the cell's model gateway, only for the apps you turned it on for. Dictation, voice and search numbers (embeddings) are not in it. Assistants and agents turn it on with `updateApp`.
- Everything stays in the cell: the answers, the scores, and Langfuse's own usage reports, which are off. One picture in its side bar, a star counter, comes from img.shields.io into your browser; the cross on that card takes it away.
- Some of Langfuse's features need a license from its maker and stay off.
