---
title: "Share knowledge with people and agents"
summary: "Share how-tos, policies and links so people, their assistants and the agents find them, and know who reads what."
area: Agents and changes
icon: search
page: /knowledge
---

Knowledge is the cell's shared notebook: how-tos, policies, decisions, links to documents. What you share here is found by the people you pick, by their own assistants (see Guide: Connect your own assistant) and, within limits, by the cell's agents, so that "how do we restore a deleted file?" gets the company's answer, not a guess. It is at `https://console.{{domain}}/knowledge`. Every account of the cell can open it, also a person without a role, because an entry is the person's own knowledge.

## Read and search

The page lists entries newest first ("Newest"). Type in the search box (titles and text) and it shows "Best matches" a moment after your last key. A title ranks above the text, words also match as prefixes (`backup` finds `backups`), and every language works the same. You read an entry if you own it or it is shared with everyone or with a group you are in or with you by name. Open an entry for its text, link, readers, who shared it and when, and its review date.

**Review due** next to an entry means its review-by date has come: it may be out of date, to you and its readers alike.

The platform's own guide is here too, marked as the platform's guide for this release with this cell's addresses. Nobody changes it and it comes with each update. Search "guide" to list it, or "guide assistant" or "guide restore" for a section.

## Share something

1. Press **Share something**.
2. **Title**: required, up to 200 characters.
3. **About**: the whole cell, or one app. It decides which agents' tasks may read it (below).
4. **Text**: steps, rules, the decision and why. Markdown stays as it is. Up to 20,000 bytes; **Load a text file** fills it from a `.md` or `.txt` file.
5. **Link**: where the rest lives, an `https://` or `http://` address, up to 2048 bytes. Give a text, a link or both; one of them is required.
6. **Review by**: an optional date. From then the entry shows **Review due**.
7. **Who reads it besides you**: **Everyone in the cell**, or groups (a group's readers include its teams, a department's include those of its teams), or **People** by username, comma separated. A username that does not exist is refused. With nobody ticked, only you read it.
8. Press **Share**.

You alone change or delete your entry: press **Change**, edit, and **Save the change**; or **Delete** then **Yes, delete for good**. A change names the version it started from, so two tabs cannot overwrite each other. The owner is the account, not the username: a later account of the same name owns and reads nothing of an earlier one. When a person is removed their entries stay readable for their readers and nobody changes them. Not even an admin reads an entry past its readers.

## What agents read

What an agent reads lands in its task's transcript, which every admin can read. So agents read less than people do:

- Agents search entries shared with everyone or with the admins, written by an admin, about the whole cell or the task's app. An entry only an ordinary person wrote and shared with everyone does not reach agents until an admin shares it in their own name.
- While an agent works for a person, it also reads what that person reads (their own entries, what is shared with them and their groups) that they or an admin wrote. This holds only while that account is active, and a task handed on to another agent keeps the same view.
- Another person's text never reaches an agent, since an agent holds more rights than most people and would be steered past their rights.
- Agents and assistants write nothing here. An assistant reads as its person, into the person's own client.
- A task that read an entry only its person reads becomes private: it writes no note, calls no outside tool, messages no outside agent and neither searches nor reads the web (see Guide: Let agents look things up on the web). Only the person it works for replies to it or decides what it proposes. Start a new task to do the rest without it.
- The platform's guide is read by agents like any entry shared with everyone.

What an agent reads here goes into the task's messages, so it reaches the model provider too (see Guide: Choose the AI models). Put no passwords or keys in an entry.

## Entries from apps

An app whose manifest has `needs.context: true` pushes its own documents into the index (documents, tickets, people), with the author and readers it knows. You read them like any other entry but never change them here: they change in the app. A removed app's entries go within ten minutes. Agents read only those an admin or the person themselves wrote; what an app writes as itself never reaches an agent.

## When something goes wrong

- "Nothing shared with you matches": the word is in an entry you may not read, or the search needs fewer or other words.
- A colleague cannot see your entry: they are not among its readers. Change it and add the group or their username.
- An agent does not know something you shared: it is not about the whole cell or the app of its task, or it is not for everyone or the admins, or a non-admin wrote it. Ask an admin to share it for everyone in their name, or put it into a note (see Guide: What the agents remember).
