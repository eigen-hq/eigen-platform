---
title: "Know what is kept about people, and for how long"
summary: "What the cell keeps about your people and when each of it goes by itself, and how to delete a conversation with the agents sooner: your answer to questions on data protection (GDPR)."
area: People and sign-in
order: 12
icon: shield
---

An employee, the works council or a customer asks what you keep about people, and for how long. Data protection law (the GDPR, in German DSGVO) gives them a right to the answer, and asks you to keep nothing longer than you need it. The cell sees to the second by itself: what stands below goes when its time is over, and nobody has to think of it.

## What goes by itself, and when

- Conversations with the agents, with every word, step and file: a year after the last word. Files handed to an agent go after 30 days, also while the conversation stays.
- Who changed what, on Changes and in the audit log: this year and the three before it. Until then it can settle who did what, should somebody claim something from you.
- Who signed in, when and from which address: 120 days.
- Who opened which app: 35 days. The log of each single call, with the address it came from: 7 days.
- What apps write into their logs: 7 days.
- What staff asked the IT for, and the answer: a year after it was settled.
- Mails and files held back for malware: 30 days. That they were found stays 90 days.
- How much AI each person used: a year, as numbers, never what they wrote.
- What the cell knows of a computer, such as whose it is and whether its disk is locked: as long as it belongs to the cell (Guide: Look after everyone's computers).
- What the agents noted about a person: until they forget it or leave (Guide: Tell the agents how you like it).
- The account of somebody who left: 20 days, then it goes with everything only they could open, their conversations with the agents too (Guide: Remove a person, or bring them back).

What people keep inside an app, such as the customers in a CRM, belongs to that app: it stays until somebody deletes it there.

A backup holds everything as it was that day. What is deleted today is gone from the cell at once, and from the backups when the last one from before goes, after 30 days unless you chose another time (Guide: How backups keep your data safe).

## Delete a conversation sooner

Everyone can delete their own conversations with the agents, whatever their role. Admins can also delete those of others which they may read. A private one is only for the person it is with, so only they delete it.

1. Open the conversation, in the corner or on Agents, `https://console.{{domain}}/agents`.
2. Press the sliders in its box, then **Delete this conversation**. When a conversation is closed, the same words stand under it.
3. Press **Delete it for good**.

Result: every word, step and file in it is gone, and nothing brings it back. What came of it stays: a change, a note, a new app. The audit log says who deleted which conversation, by its number, and nothing of what was in it.

You can also ask for it in a new conversation or through your own assistant: "Delete our conversation about my pay slip". It says which one it found and does it once you say yes.

## See who looked at your conversations

Your conversations with the agents are yours. If anyone else opens one, such as an admin or the support you let in, you see it on the conversation: a line at the top says who opened it and when. Reading your own is not someone looking, and neither are the agents.

- Open the conversation on Agents, `https://console.{{domain}}/agents`, or in the corner. The line stands at the top when someone else has looked.
- Your own assistant can tell you too: "Who has read my conversation about my pay slip?"
- A private conversation is only for the person it is with, so nobody else reaches it to look.

When you are an admin and open the conversation of someone else, they see that you did. That is on purpose: people get to know who looked at what they wrote, the way data protection law lets them ask (GDPR, Art. 15).

## If it does not work

- "Something in this conversation still waits for a yes": say yes or no to that first, then delete the conversation.
- "What came of this conversation is not done yet" or "The platform still works with this conversation": try again once that is done, mostly in a few minutes.
- "This conversation is not there any more": somebody deleted it, or its year was over.

## Details

- The API behind it is `deleteTask`. Conversations an agent had with other agents for yours go along. An agent or an assistant needs a person's yes to exactly this, never deletes the conversation it is in, and an app cannot do it at all.
- Who looked comes with the conversation itself (`getTask`), for its person and for admins, newest first, once per reader and day. It is not the audit log and names no reason; it goes with the conversation when that is deleted.
- The cell looks once an hour for what is over. A year is counted as 366 days, years of the record as calendar years in UTC: on 1 January 2027 everything before 1 January 2024 goes.
- Three years because a claim lapses three years after the end of the year it arose in (in Germany §§ 195 and 199 of the BGB). An auditor's proof reaches back as far (Guide: Hand proof to an auditor); its zip stays wherever you keep it.
- Also kept, with little or nothing about people: promises of the agents 7 days after they are settled, forgotten notes 30 days, what somebody changed in the identity's own admin console 120 days, addresses kept out for an attack 30 days, what the malware sensor saw an app do 90 days, the names of outside addresses the apps looked up 35 days, and measurements of apps and machines 30 days. Which machines joined and left stays.
- A cell on which somebody set another time for the sign-in service's own records keeps to that.
- After the cell was brought back from a backup, people and conversations deleted since that backup are there again: delete them once more.
- Answers sent on to an app that collects the agents' traces, such as Langfuse, stay there until you delete them in that app (Guide: Look into and score the AI's answers).
