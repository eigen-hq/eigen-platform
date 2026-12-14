---
title: "Set budgets for AI"
summary: "Cap what AI costs each month, for all agents, one agent, a department, an app, people's own apps, a key from outside or the knowledge search."
area: AI models
order: 3
icon: pulse
page: /ai
---

Providers charge for every token an agent, an app or an outside tool uses. A budget caps that spend per calendar month, so a bill never surprises you. Without one, agents spend without a bound.

Before you start: you need an admin role. Agents cannot set budgets; they read what was spent per day and the amount for all agents, not the other amounts.

## Set the budget of all agents

1. Open AI, `https://console.{{domain}}/ai`.
2. Under **Budget per month**, press + or − until it shows the amount. Below the lowest step it shows **No limit**.
3. Press **Apply**, or **Discard** to leave it as it was.

Result: the line in the picture moves to the new amount, and the page says whether the month fits in it.

## Set the other budgets

1. Open AI, `https://console.{{domain}}/ai`, press **Every model setting ›**, and under **Budget** press **Set up** (or **Change**).
2. Enter the **Currency**: three capital letters, such as `EUR` or `USD`.
3. Enter a monthly amount for **All agents together**, or leave it empty for no bound.
4. Enter an amount under **Each person's own apps** to let the apps people make for themselves use the AI models: one amount for everyone, counted per person over all their own apps. Empty, the models stay closed to these apps.
5. Enter an amount on the line of each agent, department, app or key from outside that needs a budget of its own, and on **Knowledge search** if a provider reads the texts for it. Leave the others empty.
6. Check the prices: **Input** and **Output** per million tokens for each model. The console fills in known models from the release's price list; compare them with what your provider charges.
7. Press **Save**.

Result: **Budget** shows what each one spent this month, with a bar, next to its amount.

## What happens at the budget

- An agent at its budget, or at the budget of all agents: a running task ends with the reason at its next model call, and new tasks wait until next month or a higher budget.
- A department at its budget: only tasks of its people end or wait. Other people's tasks go on.
- An app or a key from outside at its budget: it is refused within about a minute, and its row says "stopped".
- A person's own apps at the limit: all of them are refused within about a minute, and the row of that person says "stopped". Removing an app frees nothing: the month's spend stays with the person.
- The knowledge search at its budget: it asks the provider for nothing more and finds entries by their words until next month or a higher budget.
- At 80 percent of a budget, the admins get one mail, "A model budget is nearly used", and its line shows "Nearly used".
- Models the cell runs itself cost nothing and pass even at the budget.

## See spend per day

AI draws this month day by day: the agents' spend against their budget when there is one, else everything, last month faint behind it, and where the month ends at the pace of its full days so far (from the fourth day on). **Which models answer** draws where this month's money went: who asked on the left, the model that answered on the right, each with what it cost, and a band as wide as the money between them. A model in your cell costs nothing and has no band; a model without a price says so. **What uses AI** lists what each agent, app, assistant and key spent this month. For assistants and scripts, and for the agents:

- `getModelsSpend` gives for each day of this month and of all of last month what the cell spent on AI: `all` for everything (agents, apps, keys from outside, people's own apps and assistants, the knowledge search) and `agents` for the part the budget of **All agents together** bounds, with that budget as `monthly`. Days are the cell's days in its time zone, as the budget month is; today counts up to now. This month's `agents` add up to what **Budget** shows the agents spent.
- `getModelsSpend` also gives `models`: this month per account and model, what it cost and its tokens, for "which model costs the most?". An agent working on one app reads only that app's there.
- `getModelsTokens` gives the tokens of each agent, app and key per day over the last 30 days, and its last 24 hours against its usual day: `growth` 3 means three times as much as usual. A usual day under 1000 tokens is too little to compare with and has no `growth`. What grew most comes first, so "which app suddenly uses more AI?" is the first line. Ask Ops "what grew?" and it answers from these numbers.

The spend is what the tokens cost at the prices set now, like the budget. The API projects nothing: only what was used. The dotted line to the month's end on AI is the console's, from the pace of the full days so far.

## Good to know

- A month runs from midnight on the first to the end of the last day in the cell's time zone; Guide: Keep apps up to date says where the zone comes from and how to change it. **Budget** names the zone, such as "Since December 1, Berlin time". A budget saved in mid month counts what was already spent.
- The agents' own amounts together may not be more than the amount for all agents.
- A department's budget counts the tasks of its people and of its teams. A person in two departments counts toward both.
- An app's or a key's budget is apart from the agents' budget, and so is that of the knowledge search. It costs something only while a provider reads the texts (see Guide: Share knowledge with people and agents).
- The cell counts spend as tokens times your prices, because providers do not tell it what a call cost. Your provider's invoice is the truth.

## If it does not work

- **No price for** a model: its tokens are not counted. While something is bounded, agents with a budget wait and apps or keys with a budget stop until it has one. Type its name under **Another model** and press **Add a price**.
- "Model ... has no price": while a budget bounds agents, every model that may answer them needs a price, so the save, a new provider or a task's model is refused. A budget in US dollars takes the price of each provider's models from the release's price list when you leave it empty; enter the prices the list does not know, and all of them in another currency.
- **Reached: agent tasks wait until next month or a higher budget**: the budget of all agents is spent. Raise it, or wait for the next month.
- No warning mail came: the cell has no mail server or the admin has no address (see Guide: Set up the cell's mail). The console is then the only sign.
- The spend runs a little above the invoice: cache reads count at the full input price.

## Details

- What can have a budget: all agents together; one agent, such as Ops; a department, meaning the members of the group of kind department and of its teams; an app whose manifest has `needs.models`, for its own calls; the own apps of each person together; a key from outside (see Guide: Let outside tools use the cell's models); the knowledge search. Each amount is more than 0, and only departments, apps and keys that exist can have one.
- A task may overshoot by one model call. An app or key at its budget gets `401` until next month or a higher budget.
- The prices the console asks for are those of every model that may answer agents: each agent's own model, each provider's usual model (its fast one for an agent that uses that) and the model for long conversations.
- A model named with its version date, such as `gpt-5-2025-08-07`, takes the price of the name without the date (`gpt-5`) unless it has its own. Price a model before the cell uses it with **Another model** and **Add a price**.
- Agents report their tokens after each call; apps and keys are counted from the gateway once a minute. A budget can be passed by about one call or one minute of use.
- Not counted: the tokens of a call that fails, of a task that ends without another report, and of apps and keys while the API was down.
- The warning mail goes once per budget and month to every admin with an address, through the cell's mail server, and names each budget that is close with what it spent. A new month starts the warnings again.
- The **Tokens per hour** limit under **Routing** counts tokens, not money (see Guide: Choose the AI models).
