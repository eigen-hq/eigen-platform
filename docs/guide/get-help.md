> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Get help from the agent

Everyone who works here asks the agent in their own words: something does not work, something is missing, something looks strange. It helps, or it gets help.

You do not need to know whom to call. The agent in the bottom right corner of the console is there for everyone who works in the company, not only for the people who run its IT. Say what is wrong or what you need, as you would to a colleague. A vague sentence is enough: it asks back once if it has to.

Before you start: sign in at `https://console.cell.example.com` with your usual account. The agents need a model, which an admin connects once ([Choose the AI models](https://get.eigen-platform.com/docs/guide/models.md)); until then your question waits, the admins hear that somebody needs an answer, and it comes by itself once there is one.

## Ask

1. Press the agent in the bottom right corner (on a phone the face in the middle of the bar), or **Ask me** on Start.
2. Write what it is about: "Notes shows an empty page", "I need something for invoices", "I clicked on a strange link", "my laptop is gone".
3. Press Enter. If it asks something, press one of the answers or write your own.

Result: it answers in a few sentences, right there. What is yours to decide, it does for you: it finds an app for a job, asks for access to one in your name, locks a computer of yours that is gone, removes your own app.

## When something does not work

1. Tell it which app and what you see. You do not have to find out why.

Result: it tells you first whether the app is down for everyone or only for you. Then it passes the problem on to an agent that may look behind the scenes and repair it. You can close the page. When it is solved, or when a person has to do something first, it writes to you in the same conversation, and by mail if you are not there. When two people tell of the same problem, it is worked on once and both hear of it.

## Talk to a person

1. Press the sliders in the box, then **Talk to a person**.
2. Press **Bring in**.

Result: the people who look after your IT get a mail with your question, what the agent understood and checked, and a link to the conversation. You do not have to tell it twice.

## If it does not work

- "I am still on what you asked before": the agent works on three things for you already. Wait until one is done, or write to it there.
- "I cannot reach anyone from here yet": the people who look after your IT have no mail address in the cell. Tell them in person; they find your conversation under Agents, unless it is yours alone.
- It says that an app is there but not open to you: ask it for access. It sends the question to an admin, and you hear the answer ([Decide what staff ask for](https://get.eigen-platform.com/docs/guide/requests.md)).
- It says that no AI is connected yet: leave the question there. The admins know that somebody waits, and the answer comes in the same conversation and by mail. **Withdraw the question** takes it back.

## Details

- Admins can read what you and the agent write here, so they can help. Nobody else can.
- Once the agent opened something only you may read, such as a mail or a file of yours, the whole conversation is yours alone. Admins then see that it is there and whether it is done, not what it says. If you bring somebody in with **Talk to a person**, they read all of it; only you can still answer there.
- The agent has your rights and no more: it reads and does what you could do yourself. It never gives you something that is not open to you.
- What it passes on is what you told it about the problem. What comes back is a short answer without names of others or technical records.
- For agents and assistants: `createTask` starts a conversation, `replyTask` goes on with one, `listTasks` lists the caller's own; `reportProblem` is the call of the agent in a conversation, and `handOver` brings in a person.
