> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Let outside tools use the cell's models

Make a key so an editor, a script or another tool outside the cell can use the cell's AI models.

A key from outside lets a tool beyond the cell, such as a coding editor on a laptop, a script or a business tool, use the same AI models as the agents. The tool holds only a key of its own, which you can remove at any time; the company's provider keys stay in the cell.

Before you start: you need an admin role. A key opens access from outside the cell, so agents cannot make one.

## Make a key

1. Open AI, `https://console.cell.example.com/ai`, press **A key for a program**, then **Create a key**.
2. Under **What it is for**, enter a short lowercase name, such as `laptop`.
3. Press **Create the key**.
4. Copy the key and the address your tool asks for at once, then press **I have it**. The console shows the key only this once.

Result: the key is listed under **Keys from outside**.

## Use it in a tool

Give the tool the key and the address for the API it speaks:

- Anthropic's Messages API: `https://models.cell.example.com`
- The OpenAI-compatible API: `https://models.cell.example.com/v1`

As the model, the tool asks for `default` (the cell's usual model), `fast` (its model for short, simple work), a provider's model such as `anthropic/claude-sonnet-5-6`, or a model the cell runs itself, as `cell-` and its name (see [Run open models in the cell](https://get.eigen-platform.com/docs/guide/cell-models.md)).

## Good to know

- A key spends the company's money: its calls run on the cell's own provider keys. Give it a monthly amount under **Who may spend how much** (see [Set budgets for AI](https://get.eigen-platform.com/docs/guide/budget.md)) and a **Tokens per hour** limit under **How calls go** (see [Choose the AI models](https://get.eigen-platform.com/docs/guide/models.md)).
- A key only calls models. It cannot reach the console, the API, apps or data, and it cannot see prices or change settings.
- Its spend this month shows in the picture on AI as `laptop key`, its tokens under **Who uses the models**, and its budget under **Who may spend how much**.
- To remove a key, press **Remove** on it, then **Remove** again. The gateway refuses it within a few seconds, and its budget goes with it. If a key may have leaked, remove it at once and make a new one under another name.

## If it does not work

- The tool gets `401`: the key is wrong or removed, or it reached its budget. Its row then says "stopped at its budget: refused until next month or a higher budget".
- "too many requests": the key used up its **Tokens per hour**. The next hour refills it.
- "There is already a key of this name": the name is taken. Choose another name, or remove the old key first.
- You lost the key: the cell keeps only a fingerprint of it and cannot show it again. Remove it and make a new one.

## Details

- **What it is for**: letters, digits and dashes, starting with a letter, at most 40 characters. The name shows in the token use and in budgets as `laptop key`.
- The cell keeps only a hash of the key.
- The gateway answers over HTTPS. Most tools send the key as a bearer token (`Authorization: Bearer <key>`); an Anthropic client takes it as its auth token. A call without a valid key gets `401`.
- **Tokens per hour** applies to each key on its own; without it there is no limit. A request that empties the allowance finishes; the next ones get "too many requests" until the hour refills it.
- A key at its budget is refused until next month (in the cell's time zone) or a higher budget. It can overshoot by about one minute of use, because the cell reads the gateway's counts once a minute. Its spend counts toward the budget for everything too, and once that is used up every key is refused.
- **Who uses the models** shows a key's tokens over the last 30 days; opened, its models and calls since the gateway last started.
