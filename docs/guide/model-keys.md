---
title: "Let outside tools use the cell's models"
summary: "Make a key so an editor, a script or another system can call the cell's AI models from outside the cell."
area: Models and AI
icon: key
page: /organization
---

A key from outside lets a client beyond the cell, such as a coding editor on a laptop, a script or a business tool, call the same AI models the agents use, through the cell's model gateway. The company's provider key stays in the cell: the client holds only a key of its own, which you can remove at any time. Making a key is a decision that opens access from outside the cell, so only admins make them, and agents cannot.

## Make a key

1. Open Organization, `https://console.{{domain}}/organization`, and find **Keys from outside**.
2. Press **Make a key**.
3. Under **What it is for**, enter a short lowercase name, for example `laptop` (letters, digits and dashes, starting with a letter, at most 40 characters). The name shows later in the token use and in budgets as `laptop key`.
4. Press **Make**.
5. Copy the key at once. The console shows it once. The cell keeps only a fingerprint (a hash) of it, so it cannot show it again. If you lose it, remove the key and make a new one.

A name that exists is refused ("a key exists: remove it first to make a new one").

## Use it

The gateway answers at `https://models.{{domain}}` over HTTPS. It speaks two APIs, and the console shows both addresses with the new key:

- Anthropic's Messages API: the address `https://models.{{domain}}`.
- The OpenAI-compatible API: the address `https://models.{{domain}}/v1`.

Give the client the address and the key. Most clients send the key as a bearer token (`Authorization: Bearer <key>`); an Anthropic client takes it as its auth token. A call without a valid key gets `401`.

Model names the key can ask for:

- `default`: the cell's model, the first provider's model (see Guide: Choose the AI models).
- `cell-` and a name: a model the cell runs itself (see Guide: Run open models in the cell).
- A provider's model as `provider/model`, for example `anthropic/claude-opus-5-5`.

All of them run on the cell's own provider keys. The client therefore spends the company's money, which is why a key has limits.

## Limits of a key

- Tokens per hour: the same limit as for agents and apps, set under **Routing** in **Models**, for each key on its own. Without a limit there is none. A request that empties the allowance finishes; the next ones get "too many requests" until the hour refills it.
- A budget of its own: under **Budget**, give the key a monthly amount (see Guide: Set budgets for AI). A key at its budget is stopped: its calls get `401` until next month (in the cell's time zone) or until you raise the budget. The key's row then shows "stopped at its budget: refused until next month or a higher budget". A key can overshoot by what it uses in about one minute, because the cell reads the gateway's counts once a minute.
- A key's budget is separate from the budget of all agents, and its spend does not count toward it.
- A key with a budget needs a price for every model it uses; a model without one stops the key, since its spend cannot be counted.

## Look at what it did

Under **Models**, the token list shows the key as `laptop key` with its input and output tokens since the gateway last started. Under **Budget** the key's spend this month shows next to its cap.

## Remove a key

Press **Remove** on the key, then **Remove** again to confirm (**Keep** cancels). The gateway refuses the key within a minute. Removing a key also removes its budget. If a key may have leaked, remove it at once and make a new one under another name.

## What a key cannot do

It cannot reach anything else of the cell: not the console, the API, apps or data. It only calls models. It cannot pick a provider's key, see prices or change settings.
