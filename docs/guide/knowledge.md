---
title: "Share knowledge with people and agents"
summary: "Share how-tos, policies and links so people, their assistants and the agents find them, and choose who reads what."
area: Agents and changes
order: 5
icon: search
page: /knowledge
---

Knowledge is the cell's shared notebook: how-tos, policies, decisions, links to documents. The people you pick find what you share, and so do their own assistants (see Guide: Connect your own assistant) and, within limits, the agents. Then "how do we restore a deleted file?" gets the company's answer, not a guess.

Everyone with an account can open Knowledge, `https://console.{{domain}}/knowledge`, also a person without a role.

## Share something

1. Open Knowledge and press **Share something**.
2. Enter a **Title**.
3. Under **About**, choose the whole cell or one app. It decides which agents' tasks may read the entry.
4. Write the **Text**: steps, rules, a decision and why. **Load a text file** fills it from a `.md` or `.txt` file.
5. Or give a **Link** to where the rest lives. A text, a link or both; one is required.
6. Optional: set a **Review by** date. From then on the entry shows **Review due**, as it may be out of date.
7. Under **Who reads it besides you**, tick **Everyone in the cell**, groups, or **People** by username, comma separated. With nothing ticked, only you read it.
8. Press **Share**.

Result: the entry is at the top of "Newest", and its readers find it in the search.

## Find something

Type in the search box. A moment after your last key, the page shows "Best matches". You see your own entries, and those shared with everyone, with a group you are in or with you by name.

## What the agents read

- Agents read entries an admin wrote and shared with everyone or with the admins, about the whole cell or the app of their task.
- While an agent works for a person, it also reads what that person reads, if they or an admin wrote it.
- What an agent reads goes into its task, which every admin can read, and to the model provider (see Guide: Choose the AI models). Put no passwords or keys in an entry.

## Good to know

- Only you change or delete your entry: **Change**, then **Save the change**; or **Delete**, then **Yes, delete for good**. Not even an admin reads an entry past its readers.
- The platform's guide is here too, for this release and with this cell's addresses. Search "guide" to list it.
- Agents and assistants write nothing here.

## If it does not work

- **Nothing shared with you matches**: the word is in an entry you may not read, or the search needs fewer or other words.
- A colleague cannot see your entry: they are not among its readers. **Change** it and add their group or username.
- An agent does not know something you shared: it is not about the whole cell or the app of its task, not for everyone or the admins, or a non-admin wrote it. Ask an admin to share it for everyone in their name, or put it into a note (see Guide: Read what the agents remember).
- A task no longer writes notes or searches the web: it read an entry only its person reads, and became private. Start a new task to do the rest without it.

## Details

- Search covers titles and text. A title ranks above the text, words also match as prefixes (`backup` finds `backups`), and every language works the same. Search "guide assistant" or "guide restore" for a section of the guide. An open entry shows its text, link, readers, who shared it and when, and its review date.
- Limits: **Title** up to 200 characters; **Text** up to 20,000 bytes, Markdown kept as it is; **Link** an `https://` or `http://` address up to 2048 bytes. A username that does not exist is refused. A group's readers include its teams, a department's those of its teams.
- A change names the version it started from, so two tabs cannot overwrite each other. The owner is the account, not the username: a later account of the same name owns and reads nothing of an earlier one. A removed person's entries stay readable for their readers, and nobody changes them.
- The guide comes with each update, and nobody changes it. Agents read it like any entry shared with everyone.
- An entry an ordinary person wrote and shared with everyone reaches agents only once an admin shares it in their own name. Another person's text never reaches an agent: an agent holds more rights than most people and would be steered past their rights.
- An agent reads as its person only while that account is active, and a task handed on to another agent keeps the same view.
- A private task writes no note, calls no outside tool, messages no outside agent, and neither searches nor reads the web (see Guide: Let agents look things up on the web). Only the person it works for replies to it or decides what it proposes.
- An assistant reads as its person, into the person's own client.
- An app whose manifest has `needs.context: true` pushes its own documents here (documents, tickets, people, companies), with the author and readers it knows. You read them like any entry but change them in the app. A removed app's entries go within ten minutes. Agents read only those an admin or the person themselves wrote; what an app writes as itself never reaches an agent.
