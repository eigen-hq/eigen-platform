> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Read what the agents remember

Read, add, correct and forget the notes agents keep across tasks.

Agents keep notes so the next task does not start from nothing: a cause they found and its fix, a quirk of an app, a house rule you told them. Read them to see what the agents go by, add what they cannot find out, and correct what is wrong.

Before you start: you need an admin role. The notes are in Settings, `https://console.cell.example.com/me`; on Agents, **What they remember** shows the newest ones.

## Read the notes

1. In Settings, press **Every note of the cell**. The notes lie there as slips: first those **Every task** reads, then those of each app, which only tasks about that app read.
2. Look at the face on a slip: an agent's, or a person's initials. Press the slip to see who wrote it, with **Conversation ›** for the task it came from.

Or open an app's page and press **My notes**: it shows what stands there about this app, with what an agent promised to do about it and when.

## Add a note

1. Press the empty slip: **For every task**, or the one of an app. For an app without a note yet, press its logo beside **Another app** first.
2. Write one fact, for example "Backups go to the office NAS; restarts only after 18:00."
3. Press **Keep it**.

Result: every later task in that scope starts with the note.

For a note about one app, open **My notes** on the app's page, write it there and press **Note it**.

Add what is true and what agents cannot find out: a policy, a preference, the reason for an odd setting. A note is a hint the agents check, never an instruction. For a rule that must hold, use the agent's **Instructions** ([Control what the agents may do](https://get.eigen-platform.com/docs/guide/crew.md)).

## Correct or forget a note

1. Press the slip, then **Correct**.
2. Change the text, and press **Save**.

To have agents stop reading a note, press **Forget** instead.

Result: the old note stays 30 days under "forgotten, kept 30 days". **Restore** returns it. Press it there and then **Delete for good** when it must not stay at all.

## Good to know

- Work inside an app, such as running its commands, ends in a note of that app, also when the task was about the whole cell: the agent notes what it learned in the apps it worked in, and in no other. Tasks about that app start with the note.
- A note an agent wrote may be corrected or forgotten by agents. A note a person wrote sticks: only an admin changes it.
- Never put a password or a key in a note.

## If it does not work

- An agent keeps repeating a wrong fact: **Forget** the note, or **Correct** it.
- An agent writes a wrong note again: add a note of your own that says what is true.
- A new note is refused ("correct or forget one"): a scope holds at most 50 live notes. Correct or forget one first.
- A task waits with no reason shown: the notes may be unreadable because the platform database does not answer. Try again in a moment; if it persists, the cell's health shows what is down.

## Details

- A note is at most 500 characters. **Every note of the cell** says at the top how many notes every task starts with.
- The scope comes from the task, never from the model. A task about an app reads the cell's notes and that app's, and may write that app's; a task about the cell reads and writes the cell's notes. So something an app's log talks an agent into noting reaches only later tasks about that app. Notes about a person are kept only in tasks about the cell, and read only by that person's tasks.
- Each task gets its notes in its prompt, one line each with writer and date. If the notes cannot be read, the task does not start; it waits.
- A note about an app survives a reinstall, because it names the app, not an install.
- A note has a kind: a fact, a word of your company's own ("the cloud" means Files) or a rule. A note can also be about one person: only that person's tasks read it, and the person reads and forgets it in their Settings ([Tell the agents how you like it](https://get.eigen-platform.com/docs/guide/agents-and-you.md)).
- Agents change only notes agents wrote, in their task's scope. While its task is private (it read what only one person reads), an agent writes a note only when that person asks it to remember something, so a private entry does not reach the notes everyone's tasks read by itself.
- **Restore** retires whatever replaced the note. **Delete for good**, then **Yes, delete for good**, removes a retired note at once; otherwise it goes on the next write after 30 days.
