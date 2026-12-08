---
title: "Set budgets for AI"
summary: "Cap what AI costs each month for all agents, one agent, a department, an app or a key from outside."
area: Models and AI
icon: pulse
page: /organization
---

Providers charge for every token an agent, an app or an outside client uses. A budget caps that spend per calendar month so a bill never surprises you. Budgets are in Organization, `https://console.{{domain}}/organization`, under **Budget**. Only admins set them. Agents cannot.

Without a budget there is no bound: agents spend freely. The only other guard is the tokens per hour limit under **Routing** in **Models** (see Guide: Choose the AI models), which counts tokens, not money.

## What you can bound

- All agents together: one amount for everything the cell's agents spend in a month.
- One agent, for example Ops. The agents' own amounts together may not be more than the amount for all agents.
- A department: what agents spend on tasks of the department's people, meaning the members of the group of kind department and of its teams. A person in two departments counts toward both.
- An app that calls models (an app whose manifest has `needs.models`): its own calls, apart from the agents' budget.
- A key from outside (see Guide: Let outside tools use the cell's models): its calls, apart from the agents' budget.

A month is the company's: it runs from midnight on the first to the end of the last day in the cell's time zone (Guide: Updates explains where the cell's time zone comes from and how to change it), and the section says which zone ("Since December 1, Berlin time"). The section shows what each spent so far this month, with a bar.

## Set one

1. Under **Budget**, press **Set up** (or **Change**).
2. **Currency**: three capital letters, for example `USD` or `EUR`. It is the unit of every amount and price.
3. **All agents together**: an amount for a month, or empty for no bound.
4. Fill in the amounts you want for each **agent**, **department**, **app** and **key**. Each is more than 0. Leave a line empty for no budget of its own. Only departments, apps with `needs.models` and keys that exist can have one.
5. Fill in the prices (below), then press **Save**.

## Prices

The cell counts spend as tokens times a price you set, because providers do not tell the cell what a call cost. For each model the console asks for **Input** and **Output**: the price per million tokens, in the budget's currency. The console fills it from the price list of the release for known models ("filled from the price list of this release; check it against your provider"). Check it: a provider may charge differently.

- A model named with its version date, such as `gpt-5-2025-08-07`, takes the price of the name without the date (`gpt-5`) unless it has its own.
- Cache reads count at the full input price, so the count can run a little high against the invoice. The invoice is the truth.
- Models the cell runs itself cost nothing and need no price.
- To price a model before the cell uses it, type its name under **Another model** and press **Add a price**.
- While a budget bounds agents, every model that may answer them needs a price: the agent's own model, each provider's model in the list, and the model for long conversations. The console asks for exactly those. A save without them is refused, and so is adding a provider or a task model without a price ("no price for ... while a budget bounds the agents; an admin sets one under Budget first").

If a model has no price and spend cannot be counted, the section says "No price for ...: its tokens are not counted", and, when something is bounded, agents with a budget wait and keys or apps with a budget stop until it has one.

## What happens at the budget

- An agent that reaches its budget, or the budget of all agents, or the budget of a department whose person asked: a running task ends with the reason at its next model call, and new tasks wait in the queue. A task may overshoot by one model call. The agent works again next month or when you raise the budget.
- A department at its budget: only tasks of its people end or wait. Other people's tasks go on.
- An app or a key at its budget: it is refused within about a minute (its calls get `401`) until next month or a higher budget. Its row says "stopped".
- A model that is free (run in the cell) passes even at the budget.

The line for each budget shows "reached" or "nearly used" next to the amount. All agents together shows "Reached: agent tasks wait until next month or a higher budget".

## The warning mail

At 80 percent of a budget, the cell mails the admins once per budget and month: "A model budget is nearly used". It names each budget that is close, with what it spent. The mail goes through the cell's mail server (see Guide: System mail and mail health) to every admin with an address; without a mail server or an address nothing is sent and the console is the only sign. The section shows "Nearly used" on the same budgets. A new month starts the warnings again.

## Limits to know

- Agents report their tokens after each call, apps and keys are counted from the gateway once a minute, so a budget can be passed by about one call or one minute of use.
- Tokens of a call that fails, or of a task that ends without another report, are not counted.
- The count starts on the first of the month. A budget saved in mid month counts what was already spent that month.
- If the API was down, tokens used meanwhile by apps and keys are not counted.

## Let an agent help

An agent can neither read nor set a budget: ask it a question and it points you to **Budget**, where the spend of this month is shown.
