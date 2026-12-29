---
title: "Connect Gmail, Notion and your other tools"
summary: "Your assistant also works in the tools you use outside the cell: Gmail, Google Calendar, Slack, Notion, Jira, Todoist and some fifty more."
area: Get started
order: 7
icon: wrench
page: /assistant
---

Connect a tool once, with your own account there. From then on every assistant of yours works in it: the one you turned on in the cell, and ChatGPT, Claude or another you connected. "What did Weber write about the offer?" then looks into Gmail too, and the morning brief reads your Google Calendar.

## Connect a tool

1. Open **Your assistant**, `https://console.{{domain}}/assistant`. Under **Connected tools**, search for the tool and press it.
2. Sign in there and agree. You come back to the page, and the tool is in the list.

Most are ready, such as Notion, Jira, Todoist, Miro, Airtable, Calendly, Mailchimp or Fireflies. Gmail, Google Calendar, Google Drive and Slack need an admin once (below).

A tool that is not in the list: your assistant in the cell can work on its website, where you sign in yourself. **Ask** its name under the search starts that. Or press **Another tool, by its MCP address ›** and enter the address from its help. It works when the tool speaks MCP. Figma, Canva and Dropbox do not work yet: they let in only the programs on their own lists. One that sends you to the sign-in of a tool from the list, but is not from its maker, is refused: it would get into your account there.

Some tools, such as GitHub, have no sign-in for assistants and take a key instead. The page then asks for it: make one in your account there, mostly under API keys or access tokens, and enter it. Your assistant may do what the key allows, so give it only those rights.

You can also ask your assistant: "Connect my Notion". It gives you the link.

## What your assistant may do there

- It has your rights in the tool, never more. In Gmail it reads and writes drafts, and cannot send. In Google Drive it only reads. In Google Calendar it also makes and changes appointments. In Slack it reads what you can read, and writes as you.
- Only you and your assistants reach it. Admins, the cell's agents and the apps do not.
- What it reads there goes to the AI model your assistant uses.
- The sign-in or the key is kept in the cell. No assistant and no model sees it.

## Disconnect

Press **Disconnect** beside the tool. Your assistants no longer reach it, and nothing in the tool changes. When you leave the company's cell, all of yours are disconnected.

A tool shows **Signed out** when it ended the sign-in, for example after a new password there. Press **Sign in again**. One with a key shows **The key no longer works**: press **New key**.

## Set up Google or Slack (admins)

These let in only programs a company registered. You do it once, and everyone connects with their own account from then on. Press the tool on **Your assistant**: the steps stand there, with a button to the right page and the address to enter.

- Google: choose or create a project, give the client a name such as "Assistants" and enter the redirect address. Google switches on what is needed and shows a client ID and a client secret. With Google Workspace, set the audience to Internal under Google Auth Platform, Audience: then no one from outside gets in, and the sign-ins last. With private Gmail accounts, choose External and press "Publish app" there; in testing, Google ends each sign-in after seven days. Google then warns that the app is not verified: it is your own.
- Slack: the button opens a new app with everything filled in. Choose your workspace and press Create. The client ID and client secret stand under Basic Information. Your workspace may ask one of its admins to approve the app.

Enter the client ID and the client secret on **Your assistant**.

## Details

Assistants find the tools with `findOperation` and use them like those of an app (`callAppTool`), by the name `getMyTools` shows. The cell signs in with OAuth (PKCE, a registration of its own at each tool) and renews the access by itself. It reaches a tool only at a public `https` address. One person connects up to 20.
