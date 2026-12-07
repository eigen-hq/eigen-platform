# Guide: Work with the cell's agents

The cell's agents do the IT work that no rule covers: they find out why an app fails, answer your questions about the cell, set up mail, models and backups with you, and install apps. They act only through the platform, with an account of their own and its rights; they have no access to the machines. Two come with the cell: Ops diagnoses apps and answers asks, the packer packages apps from their Compose files.

Ask: the ask box on Overview (`https://console.{{domain}}/`) asks about the whole cell, the one on an app's page about that app. Write in your own words, or speak. Each ask becomes a task under Agents, `https://console.{{domain}}/agents`, with its own page; the operator also opens one by itself when an app needs attention. Only admins ask today; everyone else asks through their own assistant (see Guide: Connect your own assistant).

Good questions: "why is the wiki slow?", "which machines are nearly full?", "set up backups to my Hetzner bucket", "how do I invite someone?". For how to use the platform, the agents answer from this guide, with the cell's own addresses, and name the section they used; what the guide does not cover, they say so.

What an answer shows: a summary, what the agent understood, the causes it checked (each confirmed, suspected or ruled out, with the steps that show it), what it did and did not check, and its options with the change it recommends. **Depth** on the task page shows more: Summary, Reasoning, Evidence (every API call behind each claim) and Raw (everything the agent was given and said). Numbers such as a change's risk come from the platform, not from the model.

Talk back: reply on any task below its answer, also one the agent could not finish; the same agent goes on with everything it found. When it needs a decision or a fact only you have, the task shows **Waiting for your reply** with its question, on Overview and under Agents; it never asks whether to make a change, it proposes it. **Stop** stops a task that works or waits: the agent does no further step in it. A change it proposed stays under Changes, for you to decide.

What applies by itself and what waits for you. A change the platform can undo applies by itself when an admin or the platform asked for the task: a restart, an update of an app without data (of one with data, only its title or resources), a setting the app marks safe, an install from the catalog. Every other change waits for a person under **Waiting for a decision** on Changes, `https://console.{{domain}}/changes`, or on the task: deleting data, bringing back a backup over the current state, anything that reaches outside the cell, costs money or widens rights. Settings such as the backup target, mail and models are always proposals: you approve them in the task and enter passwords and keys yourself; agents never see them. Changes that applied by themselves are in the change log and in a daily mail to the admins. An update backs the app up first and brings the backup back if the app is not healthy afterwards; the task then says whether the change worked.

Tighten an agent: under Agents, **The crew** lists the agents; **Ask first** on an agent makes it ask before an update or a restart, and **Pause** stops it until you resume it (its tasks wait).

Memory: agents keep notes across tasks, one fact each (a cause they found and its fix, a quirk of an app, what you told them). Every task starts with the notes about the whole cell and its app. **Memory** under Agents shows them; add a note ("restart the wiki only after 18:00"), correct one or forget one. Notes are hints the agents check, never passwords or keys.

Knowledge: what people share under Knowledge, `https://console.{{domain}}/knowledge` (how-tos, policies, links), reaches the agents when an admin shared it with everyone or the admins, or when you or an admin shared it with you and the task works for you. This guide is there too, marked as the platform's guide; nobody changes it, and it comes with each release.

The web: off until an admin turns on **Web access** under Agents. Then the agents search the web through the cell's own search engine and read pages, for an app's current version and official image, its documentation, a known error. What they search for and the pages they read leave the cell like any visit of a website; they put no passwords, keys or people's data in them, and they name the pages their answers rest on.

What reaches the model provider: the task's messages and what the agent reads in it. See Guide: Models and keys.
