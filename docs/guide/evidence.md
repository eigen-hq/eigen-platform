---
title: "Hand proof to an auditor"
summary: "Download, in one file, how your changes, access, backups and updates were controlled in a period and what broke, and fix what it shows first."
area: People and sign-in
order: 11
icon: shield
page: /evidence
---

A customer, an insurer or an auditor asks how your IT is controlled: who approves changes, who may do what, whether backups really bring data back, what went wrong and what was done about it, whether software is kept up to date and free of known security vulnerabilities. The cell has recorded all of that by itself. You pick the period and download the proof; nobody writes anything by hand.

Before you start: you need the admin role.

## Download the proof

1. Open Evidence, `https://console.{{domain}}/evidence`. It is a tab of **Security and updates** in the sidebar, as **Evidence**.
2. Pick the period the auditor asked for: **7 days**, **30 days**, **Quarter**, **Year**, or **Other** and two days.
3. The ring shows the seven parts of the proof: light where the cell can prove it, orange where something waits to be fixed. The list beside it says the same in words.
4. Press **Download the proof**.

Result: a zip named after the period, such as `evidence-2026-09-22-to-2026-12-21.zip`. Forward this one file to the auditor as it is; nothing else is needed. The cell keeps its fingerprint in the audit log.

## Fix what it shows first

You can hand the proof over at any time. **What the auditor may ask about** lists what is still open, of all parts. Press **Fix them with me** and the agent goes through them with you, or **View** beside one to open the page it is about. Then download again: the proof reads the cell as it is now.

Press a part of the proof to open it: its numbers, what is open in it and, under **Show for technicians**, the audit controls it supports and the files in the zip that hold it.

You can also just ask the agent, for example "Our auditor wants proof for the last quarter". It answers with the parts, what to fix first and **Download the proof** right in its answer.

## What is in the zip

- `summary.html`: the summary to read and hand over, in your company's language. Open it in a browser; print it to keep it as a PDF.
- The data for the auditor's tools: `evidence.json` with everything, and one CSV per part: the changes with who approved each, the audit log, backups, restore tests, each app's backups now, the incidents, people, who opens each app, changes to rights, updates applied and waiting, the machines, and each app's known vulnerabilities from the nightly scan.
- `manifest.json` and `SHA256SUMS`: the fingerprint of every file.

## Show it is unaltered

An auditor may ask whether the file is the one the cell made. In the zip's folder, `sha256sum -c SHA256SUMS` checks every file. The last line of `SHA256SUMS` is the fingerprint of `manifest.json`; the cell keeps the same fingerprint in the **Audit log**, as "made the proof for an audit" at the moment you downloaded it. If they match, nothing was changed.

## If it does not work

- "The period has no start", "ends before it starts" or "is longer than a year": pick the period again; one file covers at most 366 days.
- "The record does not go back that far": the cell keeps its record for this year and the three before it. For the time before, take the zip you downloaded then.
- The cell could not read one of its sources (the audit log, the people, the apps): nothing is made, and the message says which. Try again in a minute; if it stays, ask the agent.

## Details

- Covered for the whole period: the changes (who asked, a person's reason, who decided, a person or a rule, how it ended, the backup taken before), the audit log, every backup and restore test, the updates applied, and every incident: an outage of an app or a part of the cell, a sign of an attack, something that was at risk, each with when it began, when it was over and what became of it. One that is not over yet stands under what to fix. Shown as they stand when you download: the people, their roles, admins, second factors and last sign-in, who opens each app and from where, the sign-in rules, the updates waiting and the machines' versions, what the last nightly scan found in each app's images (critical and high holes, which have a fix, images it could not read), with the period's changes to rights beside them.
- Left out: an agent's reason for a change and what a command printed, since both can quote logs; mail addresses; passwords and keys never.
- Each part names the controls of SOC 2 and ISO 27001 it supports. Your auditor decides whether a control is met.
- Restore tests and incidents are kept one by one from this release on; for the time before, each app shows its last test, and no incident is listed.
- Times in the summary are in your company's time; in the data they are UTC.
- The API behind it is `getEvidence` for the parts and `createEvidence` for the zip. Agents read the parts in a task an admin gave them; only people download the zip.
