> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Hand over a whole job

Someone starts, moves or leaves, a department is set up, an app opens for a team: say it in one sentence, see what was changed, and take all of it back with one press.

Someone starts on Monday, a department is split, Finance needs the new app: say it in one sentence, and the Ops agent does all of it in the right order. You keep no list of steps, and one press takes all of it back.

Before you start: you need an admin role, and the agents need a model ([Choose the AI models](https://get.eigen-platform.com/docs/guide/models.md)).

## Say what should be so

1. Press the agent in the bottom right corner of any page and write the job, for example:

- "Ben Krause starts on Monday in the Office department, ben@example.com."
- "Set up the departments Sales, Support and Finance. Sales gets the CRM and the invoice app, Finance the accounting app."
- "Anna moves from Sales to Finance."
- "Make Anna a member of the editors group in Nextcloud."

Ops reads who is in which group, who may open which app, and what each app lets the platform do inside it. When you named every app, group and person in it, it does the whole job at once.

When it had to add something, or a step deletes, it asks first, with one card: every step in order and in plain words, such as "Create Finance as a department" or "Open CRM to Finance (now: Sales)". A step nothing can take back says what it means, such as "Nothing restores it, and mail to it bounces from then on." What a step sets beside that stands under it, such as "Writes from it too: yes". Press **Yes, do it** to go ahead, or **No** to drop it. To change it, reply in your own words ("Finance should not get the CRM"), and Ops shows you a new one.

The same card stands on your start page with every step on it, also on the phone. When there are more than four, press **Look and decide** and read them all first.

Result: the steps run in order, as you. Groups and people change at once. Who may open an app, and a step inside an app, become changes under Changes that run a moment later, with a backup first where the app keeps data.

## See what was changed, and take it back

Under the answer stands **What I changed**: each thing that was really done, from the platform's own record and not from the agent's words.

1. Read it. The wrong department, a typo in the name? Press **Undo**, or write "undo that".

Result: all of it is as it was before: the account is gone and the link in its invite opens nothing, the group is gone, who was moved is back, and the apps open for whom they opened before. The sign-in name is free again, so you can say the job once more the right way.

The same **Undo** is in the audit log, on the entry of that work, also weeks later ([Read the audit log](https://get.eigen-platform.com/docs/guide/audit.md)).

What an undo cannot reach is named there before you press, such as a command that ran inside an app.

## Good to know

- A password never goes through a plan: the agent gives you a link where only you enter or read it.
- Removing a person waits for your approval, in a card of its own.
- A plan does remove a group when you ask: "Remove the group Sales, we dissolved it." The step says who loses which app, and the plan waits for your approval ([Sort people into groups](https://get.eigen-platform.com/docs/guide/groups.md)).
- An invite goes only by mail. Without mail, invite the person yourself, which shows their one-time password once ([Add a person](https://get.eigen-platform.com/docs/guide/people.md)).

## If it does not work

- A step fails: the plan stops there. The steps before it stay done, the rest did not run, and **Undo** takes back the ones that did. The agent says which step failed and why, and proposes a plan for what is left.
- "Ben Krause has signed in since", "Office is in use since" or "was changed again since" when you press **Undo**: somebody works with it by now, so the platform changes nothing. The message says what is in the way and what to do instead.
- There is no **Undo**: only admins have it, and only what was done with people, groups and who opens an app has one here. A change of an app has its own ([Decide what waits for you](https://get.eigen-platform.com/docs/guide/changes.md)).

## Details

- The tool behind it is `runPlan`. Its answer has the number of the entry in the record as `undo`, and `undoAction` with that number takes it back. Your own assistant uses the same two.
- An undo looks at everything before it changes anything, and runs as you: it needs the rights the job needed. It is an entry of its own in the audit log.
- A new account nobody used goes for good at once, not after 20 days like someone you remove.
