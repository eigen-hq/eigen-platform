---
title: "Watch the health of the cell"
summary: "Read the Overview, know what the cell warns about and by which channel, and check the cell from outside."
area: Machines and health
icon: pulse
page: /
---

The cell watches itself, so you do not have to. This section says what you see on Overview, `https://console.{{domain}}/`, what the cell warns about and by which road the warning reaches you, and how to watch the cell from outside. Overview is the front page: the cell at a glance, with the ask box for the cell's agents.

## Overview, from top to bottom

- The headline and its line answer "is everything fine?" in one sentence: "Everything is running", or the first thing that is not ("The wiki is down", "2 apps are down", "The wiki needs a look", "The cell has 2 problems"), with what to do next ("A fix is waiting for your OK", "Ops can find out why"). Under it, one line of figures: how many apps answer, when the last backup ran or that it failed, and how many decisions, agents and questions wait.
- **Live** (top right) says the page is connected to the cell and updates as things happen. "Reconnecting to the cell" means the page lost the connection and tries again; reload if it stays.
- **The ask box** (admins): type what you want ("why is the wiki slow?", "do we need another machine?") and an agent works on it. The suggestions under it come from what the cell shows now. Guide: Work with the cell's agents covers what agents do.
- **Set a backup target** appears while there is none (admins; others see **No backup target**). Press it to go to Backups: with no target nothing is backed up.
- **Agents** (admins) lists tasks agents are working on and what waits for you: changes to approve and questions an agent asked. Others see **Waiting for a decision**, with who decides each. **All tasks** and **All changes** open the full lists.
- **Your cell**: first the findings from the platform's own checks (below), then a card per machine (its disk, its apps; **needs a look** or **not ready** in warning color; click to open Machines), then four tiles: Apps (how many answer, how many are down), Backups (the last copy and where it is kept), Machines (how many are ready and the fullest disk) and Changes (how many in 30 days, how many wait). Each tile opens its page. Admins also see **Add a machine**. A moving ring on an app's logo shows an agent working on that app right now.
- **What shifted** (trends, below).
- **Done lately** is the change log's last lines: finished changes and backups, who did them, newest first. **Change log** opens Changes.

## What the cell checks and says

The cell's operator checks every minute the things under the apps: the machines (are they ready, does the container runtime answer), the platform's own services and databases, the storage, the certificates, and that its own checking still runs. A failure counts as a problem only after it outlasted a grace period, so a restart or a short reboot never raises one. A problem names what is wrong and since when. Viewers and an agent working on one app see the finding without the detail, which could name other apps. One stretch of trouble is one incident: it opens one task for the ops agent and one mail, however many findings it holds, and none if such a task opened within the hour.

On Overview, **Your cell** shows two kinds of line, each with an alert icon, the name, the reason, when it was found and who was told:

- **Planned work** on a machine (Guide: Machines: add, describe, remove): a calm line with a clock, what the work is and what waits for it. Failures it explains are no problem and mail nobody until it ends; the headline then names the planned work instead of trouble.
- A **problem**: a failure confirmed under the apps. Example names: Machine (a machine not ready), Containers on a machine (the runtime hangs), Disk fills up, Services in a namespace, Pods without a machine, Certificate issuer, Login database, Platform database, Login certificate, Storage, Volumes, Metrics store, Health checks (the cell stopped checking for 3 minutes).
- A **warning**: something that does not stop the cell yet but would soon. The cell raises these on its own, with no setup:
  - an app ran out of memory (killed for it within the last 10 minutes);
  - an app restarts again and again (a crash loop with 3 or more restarts);
  - an app near its memory limit (90 percent of it for 5 minutes in a row);
  - a certificate not renewed (a sixth of its life left);
  - a disk filling up: 65 percent full on a machine, 10 points before the storage stops placing data;
  - an app without a working backup (no copy, failed, late), and a backup target whose hourly check failed (Guide: Backups: where they go, how long they stay);
  - a restore test that failed, and a mailbox backup not uploaded for more than 26 hours;
  - mail health: the server on a blocklist, a missing DNS record, an MTA-STS policy that names other servers (Guide: System mail and mail health).
  A warning has a level that raises it and a lower one that clears it, so a value on the line does not open and close it every minute.

Ask an agent "what is wrong?" or "why did the wiki restart?": the ops agent reads the same findings (`cellHealth`), the app's logs and the changes around the time, and says what it checked, what it ruled out and what it proposes. An agent can fix what the platform can undo by itself (a restart, a narrow update); the rest waits for you.

## How warnings reach you

Findings that need a person go out once per incident, never in a flood:

- Mail to the admins: every member of the admins group with a mail address gets one mail when an app or the cell needs attention, a change failed, a default warning lasted its grace, a machine's watchdog rebooted a machine, or a security event happened (an admin added or removed, a second factor reset: the mail says who did it, a person or an agent). The mail needs a mail server (Guide: System mail and mail health); the line under a finding says "the admins were mailed" or "no admin has a mail address". A warning found more than an hour before the cell could mail is not mailed late.
- **Warning channels**: the same warnings also go to chat, push and incident services. Under Organization, `https://console.{{domain}}/organization`, section **Warning channels** (admins): press **Add a channel**, give it a **Name** (lowercase letters, digits and hyphens, such as `ops-chat`) and the service's **Webhook or service URL**, and press **Send a test and save**. The cell sends a test message first and saves the channel only if it arrives. Which URL to paste:
  - Slack, Discord, Google Chat, Microsoft Teams (a workflow) and ntfy.sh: the webhook address the service gives, as it is.
  - Any other service with a webhook: its https address. It gets the title and message as JSON.
  - Telegram: `telegram://BOT_TOKEN@telegram?chats=@channel`. Matrix: `matrix://USER:PASSWORD@HOST?rooms=!ROOM:HOST`. Mattermost: `mattermost://HOST/WEBHOOK_TOKEN`. ntfy on your own server: `ntfy://HOST/TOPIC`. Gotify: `gotify://HOST/APP_TOKEN`. Pushover: `pushover://shoutrrr:API_TOKEN@USER_KEY/`. PagerDuty: `pagerduty:///INTEGRATION_KEY`. Others on the list: Rocket.Chat, Zulip, Pushbullet, Signal, Opsgenie, IFTTT.
  The address holds the service's token, so the cell keeps it as a secret and never shows it again. **Send a test** tries a channel later; **Remove** deletes it. A cell without a mail server sends warnings to channels alone, and with neither, the console is all you get. A channel can only reach services on the internet, never one inside the cell. A warning counts as told once it went out anywhere, so nobody gets it twice. Scripts use `listChannels`, `setChannel`, `testChannel` and `removeChannel`.
- The daily mail: once a day the cell mails the admins a summary of the changes agents applied by themselves (a restart, a narrow update, a safe setting, a catalog install): when, what, which agent and why, how it ended, with links. A quiet day sends none. It is only mail (no channel).
- A reboot by a machine's own watchdog (Guide: Machines: add, describe, remove) sends a mail every time.
- Budget mails go to the person concerned (Guide: Set budgets for AI).

If a warning does not reach you, check in order: the account has a mail address (Organization, People), the mail server works (System mail), a channel's **Send a test** arrives, and the line under the finding says who was told.

## What shifted

Under Overview, **What shifted** compares each app and machine over the last day or week (switch **Day** and **Week**) with the same span before: how many probes reached the app (reach), response time, server errors, memory and processor. Only real moves are listed, worse first: reach by at least 1 point, or the others by at least a quarter and at least 50 ms, one error an hour, 64 MiB of memory or 50 millicores of processor. Each line shows the app or machine, where the figure was and is on one scale (worse in the warning color), the move and, for admins, the actions that ran on it in the span (an update, a restart), each opening its details. A shift next to an action is no proof that the action caused it; ask an agent to look. The page sends no warning for a shift. The history keeps 30 days. Personal apps are left out. Agents use `trends`.

## Watch the cell from outside

A page inside the cell cannot tell you the cell is down. Point an uptime service (UptimeRobot, Better Stack, a script) at `https://api.{{domain}}/v0/health/public`. It needs no sign-in and answers one word and nothing else, so it can stay public:

- `ok`: the cell is healthy.
- `planned`: planned work on a machine explains a failure; it counts once the work ended (Guide: Machines: add, describe, remove).
- `degraded`: a problem is confirmed under the apps. HTTP 200 for all three.
- `down`, with HTTP 503: the cell stopped checking itself.
- No answer at all: the cell or its address is down, or the network to it. Treat it as down too.

The call is `publicHealth`.

## When something looks wrong

- An app is down or does not answer: open it from Apps, `https://console.{{domain}}/apps`, or ask the ops agent. A failed change leaves the app running as before and asks for a look.
- A machine shows **not ready**: look at it at the hoster; after 30 minutes you can declare it gone (Guide: Machines: add, describe, remove).
- The disk warning: free space or add a machine; the warning names what takes the space (data, images or the rest).
- A warning that keeps coming back right after you cleared it: the line that raises it is above the line that clears it; fix the cause, not the number.
- Overview says **Cell health** "The platform's findings could not be read": the API could not read them; reload, and if it stays, the cell's own services have a problem.
