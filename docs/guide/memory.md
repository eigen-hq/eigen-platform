---
title: "What the agents remember"
summary: "Read, add, correct and forget the notes agents keep across tasks, and know what they are for."
area: Agents and changes
icon: draft
page: /agents
---

Agents keep notes so the next task does not start from nothing: a cause they found and its fix, a quirk of an app, a house rule you told them ("backups go to the office NAS; restarts only after 18:00"). A note is one durable fact of at most 500 characters. Notes are hints the agents check, never instructions, and never passwords or keys.

The notes are under **Memory** at the foot of `https://console.{{domain}}/agents`. Only admins see and change them.

## Who reads what

A note is about the whole cell or about one app. The scope comes from the task, never from the model.

- A task about an app reads the cell's notes and that app's, and may write that app's.
- A task about the cell reads and writes the cell's notes.

Every task starts with the notes it may read, in its prompt, one line each with its writer and date. So something an app's log talks an agent into noting reaches only later tasks about that app, never the cell's notes or another app's. A note about an app survives a reinstall, because it names the app, not an install. If the notes cannot be read, the task does not start; it waits.

## What you see

**Memory** says how many notes every task starts with. Notes are grouped under "The whole cell" ("every task reads these") and under each app ("tasks about this app read these"). Each shows its text, the writer (a person, or an agent with a link to the task it came from), the time and a tag **Agent** or **Person**.

## Add a note

1. Press **Add a note**.
2. **About**: choose the whole cell or an app.
3. **Note**: one fact, with its evidence, for example "Backups go to the office NAS; restarts only after 18:00." Up to 500 characters.
4. Press **Keep the note**.

Use it for things that are true and that agents cannot find out: a policy, a preference, the reason for an odd setting. For rules that must hold, use the agent's instructions (see Guide: Control what the agents may do): a note is only a hint.

## Correct and forget

- **Correct** opens the note; **Save the correction** replaces it. The old text is kept as a retired note.
- **Forget** retires the note: agents stop reading it.
- A forgotten or replaced note stays 30 days under "forgotten or replaced, kept 30 days", then goes on the next write. **Restore** brings it back (and retires whatever replaced it). **Delete for good**, then **Yes, delete for good**, removes it at once.
- A scope holds at most 50 live notes. A 51st is refused ("correct or forget one"), so what the prompt carries stays small.
- Agents change only notes that agents wrote, in their task's scope. A note a person wrote sticks: the agent cannot correct or forget it. Only an admin does.

## What agents do with notes

An agent writes a note when it learns something worth keeping: a diagnosis and what fixed it, a quirk, a decision you gave in a reply. It can correct or forget its own notes. It does not write while its task is private (it read what only one person reads, see Guide: Share knowledge with people and agents), so a private entry cannot leak into the notes everybody's tasks read.

## When something goes wrong

- An agent keeps repeating a wrong fact: **Forget** the note, or **Correct** it.
- A note an agent wrote is wrong and it writes it again: add a note of your own that says what is true.
- A task waits with no reason shown: the notes may be unreadable (the platform database does not answer). Try again in a moment; if it persists, the cell's health shows what is down.
