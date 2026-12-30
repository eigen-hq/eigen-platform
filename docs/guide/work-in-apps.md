> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Let agents work inside your apps

Ask Ops or your own assistant to create, change or delete things inside an app, as you and with your rights there.

The agents do work inside the cell's apps for you: "create a task in Kaneo for the Mueller offer, due Friday", "close every ticket older than a year in project X", "share the folder Offers with Sales". They work as you, with your rights in that app: they see only what you may see there and do only what you may do. Your own assistant works the same way.

Before you start: everyone who works here can ask the agent ([Get help from the agent](https://get.eigen-platform.com/docs/guide/get-help.md)) or their own assistant ([Connect your own assistant](https://get.eigen-platform.com/docs/guide/assistant.md)). Without admin rights the agent reads and adds things in the apps for you; what changes or deletes you do in the app itself or through your own assistant. Apps need nothing set up for this.

## Ask

1. Ask Ops on Agents, `https://console.cell.example.com/agents`, in your own words. Name the app.
2. Ops reads first, as you: what is there, and how the app does the job, from its tools, its own API or its command line.
3. Everything that changes or deletes comes as one card that says what happens in which app; more than one thing stands there step by step. Where the app can say it itself, you read the app's own words, such as "Send invoice 2026-041 to Bakery Sommer".
4. Press **Yes, do it**.

Result: the steps run as you. Ops answers with what the app made or changed (numbers, titles), taken from the app's own answer.

You need not stay for it. What you asked for goes on when you close the browser or sign out, for a week from your last message in the task. To stop it, press **Stop** in the task. A new password or **Sign out everywhere** holds all of them until you write again, and signing out an assistant holds what you asked through it.

Reads run at once, and so do app tools that only add something. Nothing that changes or deletes runs before you approve it, unless you let calls like it run by themselves (below). Once Ops has read an app as you, the task is yours alone: only you reply to it, and nothing of it leaves the cell unless you ask for that or say yes to it.

## Let a call you approve every week run by itself

When Ops fixes the same thing in an app again and again, such as enabling an account the directory sync locked, you can stop approving it each time. Only admins can.

1. On the plan's card, under the step, tick **From now on, let calls like this run in** the app **without asking**. When the plan holds several calls alike, such as enabling two people, one tick covers them all and says which steps.
2. The call shows part by part. Every part stays exactly as it is unless you press it: a pressed part reads **any** and may differ next time. For "enable jonas" press jonas, and Ops may enable other people by itself, never do anything else. Where alike steps differ, that part is already open.
3. Read the three lines below the parts: what the rule allows, that the app is backed up before each run, and what it never allows. By approving, you vouch that such calls give nobody more rights and move no money: the platform cannot see that in a call.
4. Press **Yes, do it**.

Result: the plan runs, and from then on a call like it runs as the person the task is for, as a change: the app is backed up first, then the call goes, then the app's health is checked. Each one is in the change log under Changes, `https://console.cell.example.com/changes`, with the app's answer and the backup from right before it, and Ops names both in its answer. The app's page lists the rule under **What agents do here without asking** (open **Show for technicians**); **Undo** makes such calls wait for you again. If you leave the tick off, the same call is not offered again for 30 days.

Some steps never offer this and say why under the step, as **Asks you each time**: a call in an app without backups, a call that deletes, a call that names a web address or a mail address or that the app's own description says reaches outside the cell, a POST the app does not describe as only making something, and an app tool the app does not mark as staying inside the cell or marks as destructive. These always wait for you.

To have every call wait for you again for a while without taking the rules back: on Agents, set **Work inside an app** to **Asks you** ([Control what the agents may do](https://get.eigen-platform.com/docs/guide/crew.md)).

## When an app wants a key of yours

Several apps from the catalog make you a key by themselves the first time an agent works in them for you: Documenso, ERPNext, Kaneo, listmonk and Paperless among them. Open the app once before, so that it knows you. There is nothing else to do.

Some apps take only keys you make in them yourself: Forgejo, for example, or an app you brought. Ops then says so and asks for one, once per app:

1. In the app, make a key in your own settings: an API token, access token or app password, with the rights the jobs need.
2. Ops's card has a field for it: paste the key there and press **Yes, do it**. The key goes to the app only; Ops never sees it.

Result: from then on, agents and your own assistant work in that app as you, with that key. Deleting the key in the app ends it.

## If it does not work

- "... has to say a word before I go on in ...": your last message in this task is more than a week old, or since then you were signed out everywhere, got a new password or signed out the assistant you wrote through. Reply to the task, and Ops goes on.
- "From here nothing works in ... for ...": an app or somebody else's agent began this task, or it is about an alarm. Ask for it in a conversation of your own.
- "... does not take the cell's sign-in": the app wants a key of yours (above).
- "... does not know you yet", with your name: open the app once, then ask again.
- "... refused ...'s key": the key was deleted in the app or lacks a right. Make a new one.
- "... asks first": what the step does reads differently by now, because somebody changed the invoice, for example, or an earlier step of the plan had to come first. Nothing of that step happened. Ops shows you the step again as it is now.
- The app refuses a step: you have no right for it in that app. Ask the app's owner, or an admin of the app.
- Ops finds no way in: the app has no tools, no description of its API and no command line Ops can read. Ops says what it tried.

## Details

- Ops finds an operation in the description the app serves of its API (`findAppApi`) or in its docs, and calls it (`callAppApi`). Only GET and HEAD read; any other call, and an app tool that may destroy, is a step of a plan (`runPlan`, step `call` or `tool`) that runs as the person who approves it, unless a rule of the app covers it.
- What goes outside the cell goes at once only to whom you named: an address, or a person here by name. "Answer the mail from Müller" waits once, and the card shows the address; "answer mueller@example.com" does not. This way a text in an app cannot make an agent send your data somewhere.
- A rule keeps the call you approved: the same app, the same method and path, the same headers, the same fields in its body, the same tool with the same arguments. A part you opened takes any plain value of the same kind (a word, a name, a whole number), never a path, a link or several words with symbols. Where the app describes its API, only the parts of the path its description names as parameters open, so a rule always reaches the same operation. A rule runs only in a task for an active admin that was not opened through an assistant, and not while another change of the same task failed, was declined or still runs. Your own assistant gets nothing from these rules: it works as you anyway.
- What may become a rule is read from facts: the method (PUT and PATCH set something, a POST may do anything unless the app's description says it makes something, a DELETE removes), the app's own description of its API (fields that hold a mail address or a link, callbacks) and the marks an app gives its tools. Whether a call gives someone more rights or moves money is in no call or description: you vouch for that.
- The change of a call that ran by a rule holds the call itself, never what the app answered beyond its status: that stays in the task. To undo one, restore the backup the change names ([Restore data from a backup](https://get.eigen-platform.com/docs/guide/restore.md)); an app that turns unhealthy after the call keeps its data for you to decide, with that backup named.
- An app that asks before it sends or deletes something is asked for its words when Ops plans the step, and your yes answers it: one yes, no second one in the app. Such a step always waits for you, also when you asked for the job. An assistant of yours that can put a question to you shows you the app's own; for any other the step waits as a card in the app.
- A body or tool arguments with a key twice are refused: the app might read the other one.
- An app behind the cell's sign-in knows you by it, or by your key once you gave one. Nextcloud takes the cell's sign-in as yours, and makes your account there if you never opened it: that first call takes about half a minute. Other apps with their own sign-in get a token of you meant for that app alone, a key the app makes for you, or your key once you gave one. A key the app makes has your rights in the app and no more; the cell keeps it, and no agent or assistant ever sees it.
- Your own assistant calls the same operations through the cell's MCP address, and its calls run at once: it is yours. It never sees a key: it gives you a link to enter one; `listMyAppKeys` lists the apps you gave one for and `removeMyAppKey` drops one.
- Work an app does for another app while nobody is signed in is not covered: there is nobody to act as.
