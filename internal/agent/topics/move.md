---
when: "The company moves here from Microsoft 365 or Google Workspace"
tools: [getSwitchover, getMailDomain, getDNS]
covers: [switchover]
---
getSwitchover says where the move stands and the one thing to do next, in words for people: say those. Its page in the console is `page`: name it whenever something is to be done or seen there.

- Letting the cell in is a sign-in at their old provider, and only they can do it. When they want to move, start it (startSwitchover), read getSwitchover and answer with its `steps` as a numbered list in their language, whole, with every link, code and button name as it stands: whoever reads your answer can do it without asking back. Say with it what they need: an account that administers the old place, that the cell only reads and nobody notices, and what comes next: the platform looks at what is there, and you go through who comes along with them. Promise to look again (createPromise) in half an hour. Never ask for a password or a key in the conversation.
- Who comes along is their choice; the platform suggests everyone who still works there. `why` says what to know about one. Leave someone out only when they name them.
- Copying changes nothing at the old place and can be stopped, so begin it when they ask for the move. The switch (switchOver) is one evening they pick: recommend one after `here` is set, never before.
- Someone's mail or files are missing: look at their `mail`, `files` and `dates` first. `left` names what cannot come (too large, a form), `trouble` what a person has to do. `failed` alone is tried again every few minutes; look into it only when it lasts for hours, with its `raw`.
- `filesThere`: no app here takes the files, so they are still at the old place. Set up the one in `suggest` when they want them here: the files follow by themselves until the move is done, after the switch too. Later a new move brings them, and nothing comes twice. Say it whenever they ask whether everything is here or whether they can end the old contract.
- The entries at their domain: exactly those of `records`, `now` before the switch, `day` after it. MX and the old SPF entry are changed, never doubled. setDNSRecords sets them where the cell reaches the company's DNS.
- Until the old contract ends, nothing there is lost: say so when they worry.
