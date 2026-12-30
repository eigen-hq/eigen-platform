> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Read the agent's letter

Once a week the agent looks after everything by itself and writes you what it did, what is coming and what it recommends.

You do not have to know what to ask. Every Monday morning at six the agent walks through your whole cell, as a good head of IT would: what keeps coming back, what runs out and when, whether you could lose something, who could get in, what you pay for and nobody uses. What it can undo, it repairs right away. Then it writes you a short letter.

Some things go wrong so slowly that no warning rings. The platform looks for those itself before each letter, and the agent takes them up: an app that needs a little more memory every day and would stop in a few weeks, an account nobody has used for three months, something that has waited for you for more than a week.

A real problem never waits for this. A warning, a failed update or a request starts its own work the minute it happens.

Before you start: the agents need a model ([Choose the AI models](https://get.eigen-platform.com/docs/guide/models.md)). The first letter comes the morning after your first app.

## Read it and answer

1. Open the letter from the mail, from Start on a day when nothing else waits (**Read my letter**), or on Agents behind **Routine check**.
2. It starts with how things are. When all is well, that is the whole letter.
3. What it recommends stands below, with what you gain and what happens without it. Press **Go with this** on what you want. Each one stands for itself: a yes to one does not turn down the others. They keep their button, today and later in the week.
4. To ask something or say no, write in the box below, for example "why did the wiki stop?" or "leave Ben's account, he is on leave". It reads that before its next round and does not bring it up again.

Result: the agent carries out what you said yes to and tells you below the letter. The letter itself stays as it was written, with **Agreed** or the change under what somebody took up.

## Have it look now, or change how often

1. Open Agents, `https://console.cell.example.com/agents`, and press **Routine check**.
2. Press **Look now** when you want to know how things stand today, for example before a holiday.
3. Under **How often**, pick **Daily**, **Weekly**, **Monthly** or **When I ask**.

You can also just tell the agent, or your own assistant: "look after everything now", "write me only once a month".

## If it does not work

- It says that no AI is connected yet: connect one ([Choose the AI models](https://get.eigen-platform.com/docs/guide/models.md)).
- It says that no agent makes rounds: Ops is paused, or its rounds were turned off. Press **Resume** in its room, or give the rounds back under **Takes** ([Control what the agents may do](https://get.eigen-platform.com/docs/guide/crew.md)).
- No mail came, but the letter is on Agents: the cell cannot send mail yet, or the admins have no address ([Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md)).

## Details

- The letter goes once to every admin, at most two days after the round. A round you started with **Look now** sends no mail: you read it where you asked. It is the same round as Monday's and reads nothing that only you may see, so every admin may read its letter. That stays so when one of you answers it: only what the two of you wrote since can become private, for example because the agent opened your mail for it.
- It comes at 06:00 in the cell's time zone: weekly on Monday, monthly on the first.
- On its round the agent reads all of the company's apps and changes only what an undo restores. It never installs an app, opens something to others, invites someone or spends money on an idea of its own: that stands in the letter as a recommendation. People's private apps it leaves alone.
- A round costs what its work costs, within the budget you set ([Set budgets for AI](https://get.eigen-platform.com/docs/guide/budget.md)). In most cells that is one task a week.
- For scripts and assistants: `getRounds` and `setRounds`; `listNoticed` has what the platform found for the next letter; a round now is `createTask` with the kind `round`.
