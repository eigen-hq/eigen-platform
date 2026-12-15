---
title: "Let outside tools use the cell's models"
summary: "Make a key so an editor, a script or another tool outside the cell can use the cell's AI models."
area: AI models
order: 4
icon: key
page: /ai
---

A key from outside lets a tool beyond the cell, such as a coding editor on a laptop, a script or a business tool, use the same AI models as the agents. The tool holds only a key of its own, which you can remove at any time; the company's provider keys stay in the cell.

Before you start: you need an admin role. A key opens access from outside the cell, so agents cannot make one.

## Make a key

1. Open AI, `https://console.{{domain}}/ai`, press **Models and budgets ›**, and under **Keys** press **Make a key**.
2. Under **What it is for**, enter a short lowercase name, such as `laptop`.
3. Press **Make**.
4. Copy the key at once. The console shows it only this once.

Result: the key is listed under **Keys**, and the console shows the two addresses to give the tool one click deeper.

## Use it in a tool

Give the tool the key and the address for the API it speaks:

- Anthropic's Messages API: `https://models.{{domain}}`
- The OpenAI-compatible API: `https://models.{{domain}}/v1`

As the model, the tool asks for `default` (the cell's usual model), `fast` (its model for short, simple work), a provider's model such as `anthropic/claude-opus-5-5`, or a model the cell runs itself, as `cell-` and its name (see Guide: Run open models in the cell).

## Good to know

- A key spends the company's money: its calls run on the cell's own provider keys. Give it a monthly amount under **Budgets** (see Guide: Set budgets for AI) and a **Tokens per hour** limit under **Routing** (see Guide: Choose the AI models).
- A key only calls models. It cannot reach the console, the API, apps or data, and it cannot see prices or change settings.
- Its spend this month shows on AI under **Where the money goes** as `laptop key`; under **Models and budgets ›**, its tokens show under **Providers** and its budget under **Budgets**.
- To remove a key, press **Remove** on it, then **Remove** again. The gateway refuses it within a minute, and its budget goes with it. If a key may have leaked, remove it at once and make a new one under another name.

## If it does not work

- The tool gets `401`: the key is wrong or removed, or it reached its budget. Its row then says "stopped at its budget: refused until next month or a higher budget".
- "too many requests": the key used up its **Tokens per hour**. The next hour refills it.
- "a key exists" when you make a key: the name is taken. Choose another name, or remove the old key first.
- You lost the key: the cell keeps only a fingerprint of it and cannot show it again. Remove it and make a new one.
- A key with a budget is stopped: a model it uses has no price, so its spend cannot be counted. Set the price under **Budget**.

## Details

- **What it is for**: letters, digits and dashes, starting with a letter, at most 40 characters. The name shows in the token use and in budgets as `laptop key`.
- The cell keeps only a hash of the key.
- The gateway answers over HTTPS. Most tools send the key as a bearer token (`Authorization: Bearer <key>`); an Anthropic client takes it as its auth token. A call without a valid key gets `401`.
- **Tokens per hour** applies to each key on its own; without it there is no limit. A request that empties the allowance finishes; the next ones get "too many requests" until the hour refills it.
- A key at its budget is refused until next month (in the cell's time zone) or a higher budget. It can overshoot by about one minute of use, because the cell reads the gateway's counts once a minute. Its spend does not count toward the budget of all agents.
- The token list under **Models** shows a key's input and output tokens since the gateway last started.
