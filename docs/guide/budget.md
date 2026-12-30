> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Set budgets for AI

Cap what AI costs each month: one budget for everything, and below it, if you like, one for an agent, a department, an app, people's own apps, a key from outside or the knowledge search.

Providers charge for every token an agent, an app or an outside tool uses. One budget caps all of it together per calendar month, so a bill never surprises you. The first provider you connect brings one: $50 a month, unless you enter another amount beside the key; a model on a server of your own is free and brings none. Without one, nothing holds what AI costs. Limits for a single agent, app or person are optional and sit below it.

Before you start: you need an admin role. Agents cannot set budgets; they read what was spent per day and the amount for everything, not the other amounts.

## Set the budget for everything

1. Open AI, `https://console.cell.example.com/ai`.
2. Under **How much may it cost**, press + or − until it shows the amount. Below the lowest step it shows **No limit**.
3. Press **Apply**, or **Discard** to leave it as it was.

Result: the line in the picture moves to the new amount, and the page says whether the month fits in it. It holds for the agents, the apps, people's own apps and assistants, keys from outside and the knowledge search together.

## Give one of them a limit of its own

1. Open AI, `https://console.cell.example.com/ai`, and under **How much may it cost** press **Each one's limit ›**.
2. Set an amount for **All AI together**, or leave it empty for no bound.
3. Set an amount for **Each person's own apps** to let the apps people make for themselves use the AI models: one amount for everyone, counted per person over all their own apps. It is 5 from your first provider on. Empty, the models are closed to these apps.
4. Press **Agents**, **Departments**, **Apps** or **Keys from outside** to open its lines, and set an amount for each agent, department, app or key from outside that needs a budget of its own, and on **Knowledge search** if a provider reads the texts for it. Type it, or press + and −. Leave the others empty.
5. Open **What a model costs** to choose the **Currency**, such as Euro, and to see what each model takes for a million tokens it reads and for a million it writes. The platform fills in the models it knows, so you do not have to enter anything. Where it says "a guess", you may enter the price from your provider's page.
6. Press **Save**.

Result: **Who may spend how much** shows what each one spent this month next to its amount, as a bar.

## What happens at the budget

- The budget for everything: whatever uses AI pauses, all of what follows here. Apps go on running and answer without AI, and backups and updates never stop.
- An agent at its budget, or at the budget for everything: what it works on and what it is asked now waits, and the conversation says so. It goes on where it was at once when an admin raises the budget, otherwise on the first of the next month. Nothing asked meanwhile is lost.
- A department at its budget: only tasks of its people wait. Other people's tasks go on.
- Start asks the admins once per used-up budget, as soon as something waits for it: who waits, and **Raise it to** with an amount that lasts to the month's end at the pace so far and leaves a tenth to spare. One press is enough. The same button stands in a conversation that waits.
- An app or a key from outside at its budget: it is refused within about a minute, and its row says "stopped".
- A person's own apps at the limit: all of them are refused within about a minute, and the row of that person says "stopped". Removing an app frees nothing: the month's spend stays with the person.
- The knowledge search at its budget: it asks the provider for nothing more and finds entries by their words until next month or a higher budget.
- At 80 percent of a budget, the admins get one mail, "An AI budget is nearly used up", and its line says "nearly". When it is used up they get one more, "An AI budget is used up".
- Models the cell runs itself cost nothing and pass even at the budget.

## See spend per day

AI draws this month day by day: what all AI cost, last month faint behind it with its name and amount, the budget as a line across, and where the month ends at the pace of its full days so far (from the fourth day on). The picture at the top draws where this month's money went: who asked on the left, the model that answered on the right, each with what it cost, and a stream of lights as wide as the money between them. A model in your cell costs nothing and has no stream; one whose price nobody knows says "a guess". Under **Who uses it** AI names one that used far more than on its usual day, and offers to find out why. For assistants and scripts, and for the agents:

- `getModelsSpend` gives for each day of this month and of all of last month what the cell spent on AI: `all` for everything (agents, apps, keys from outside, people's own apps and assistants, the knowledge search) and `agents` for the agents' part of it, with the budget for everything as `monthly`. Days are the cell's days in its time zone, as the budget month is; today counts up to now. This month's `all` add up to what **Who may spend how much** shows for all AI.
- `getModelsSpend` also gives `models`: this month per account and model, what it cost and its tokens, for "which model costs the most?". An agent working on one app reads only that app's there.
- `getModelsTokens` gives the tokens of each agent, app and key per day over the last 30 days, and its last 24 hours against its usual day: `growth` 3 means three times as much as usual. A usual day under 1000 tokens is too little to compare with and has no `growth`. What grew most comes first, so "which app suddenly uses more AI?" is the first line. Ask Ops "what grew?" and it answers from these numbers.

The spend is what the tokens cost at the prices set now, like the budget. The API projects nothing: only what was used. The sparks to the month's end on AI is the console's, from the pace of the full days so far.

## Good to know

- A month runs from midnight on the first to the end of the last day in the cell's time zone; [Keep apps up to date](https://get.eigen-platform.com/docs/guide/updates.md) says where the zone comes from and how to change it. The months and days of AI run in that zone. A budget saved in mid month counts what was already spent.
- The agents' own amounts together may not be more than the amount for everything. The other limits may: whichever is used up first holds.
- A department's budget counts the tasks of its people and of its teams. A person in two departments counts toward both.
- What an app, a key, an assistant or the knowledge search spends counts toward the budget for everything too. The search costs something only while a provider reads the texts (see [Share knowledge with people and agents](https://get.eigen-platform.com/docs/guide/knowledge.md)).
- The key you connect a provider with is all it takes: every answer says how many tokens it used, and the cell counts them at the provider's price for each kind: read, read from the provider's cache, put into that cache, and written. It comes close to the invoice, which stays the truth. What you use with the same account outside the cell is only on the invoice.

## If it does not work

- AI says it does not know what a model costs: the price list has no such model, so its use counts at a guess that is rather high, and a budget may be used up too early. Everything goes on. Press **Set a price** on AI and enter what your provider's page says; the month so far is counted anew at that price.
- A server of your own (at an address inside your network) counts as free. Does it pass the questions on to a paid provider? Then enter that provider's price.
- **The budget is used up**: the budget for everything is spent, and what uses AI waits until next month or a higher budget. Raise it with the button on Start or on AI, or wait for the next month. Your apps, backups and updates keep running either way.
- No warning mail came: the cell has no mail server or the admin has no address (see [Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md)). The console is then the only sign.

## Details

- What can have a budget: all AI together; one agent, such as Ops; a department, meaning the members of the group of kind department and of its teams; an app whose manifest has `needs.models`, for its own calls; the own apps of each person together; a key from outside (see [Let outside tools use the cell's models](https://get.eigen-platform.com/docs/guide/model-keys.md)); the knowledge search. Each amount is more than 0, and only departments, apps and keys that exist can have one.
- A task may overshoot by one model call. An app or key at its budget gets `401` until next month or a higher budget.
- Where a price comes from: what an admin entered; else the price list of the release, for the models of the usual providers; a server of your own is free; a version newer than the list counts as the one before it; and a model nobody knows counts at a price that is higher than that of nine in ten models. `getModelsBudget` names those models as `unpriced`, and `guess` is what they count at.
- In another currency than US dollars, a price from the list is converted at the euro reference rate of the European Central Bank as of the release, and a tenth is added so that the budget holds when the dollar rises. When you change the currency, the other budgets are converted.
- A model named with its version date, such as `gpt-5-2025-08-07`, takes the price of the name without the date (`gpt-5`) unless it has its own. Price a model before the cell uses it with **Another model** under **What a model costs**.
- Agents report their tokens after each call; apps and keys are counted from the gateway once a minute. A budget can be passed by about one call or one minute of use.
- Not counted: the tokens of a call that fails, of a task that ends without another report, and of apps and keys while the API was down.
- The warning mail goes once per budget and month to every admin with an address, through the cell's mail server, and names each budget that is close or used up with what it spent. A new month starts the warnings again, and a budget that was raised and is used up once more is told once more.
- The **Tokens per hour** limit under **How calls go** counts tokens, not money (see [Choose the AI models](https://get.eigen-platform.com/docs/guide/models.md)).
