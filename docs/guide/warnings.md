> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Get warnings by mail or chat

Choose who hears about problems, and by which channel, and watch the cell from outside.

When something needs a person, the cell tells the admins once per incident, never in a flood, and again only when it gets worse or lasts for weeks: by mail, and in your chat if you add a warning channel. Add an uptime service too, because a cell that is down cannot warn you.

## Get warnings by mail

1. Set up the cell's mail ([Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md)).
2. Make sure each admin has a mail address, under Team. Each admin changes their own in Settings under **Where I reach you** ([Tell the agents how you like it](https://get.eigen-platform.com/docs/guide/agents-and-you.md)). An admin with a mailbox on the cell and no other address gets the warnings there.

Result: every member of the admins group with a mail address gets one mail when an app or the cell needs attention, a change failed, a warning needs a person, a machine rebooted itself, or a security event happened, such as an admin added or removed.

Every mail and message is built the same way: what happened, what it means for your people, what the cell already did, and what is left for you, with one button to the right page. What only a technician needs is in small print at the end.

## Send warnings to chat

1. Open Settings, `https://console.cell.example.com/me`, press **Where I reach you**, then **Channels**.
2. Press **Add a channel**.
3. Give it a **Name** of lowercase letters, digits and hyphens, such as `ops-chat`.
4. Paste the service's address into **Webhook or service URL**: for Slack, Discord, Google Chat, Microsoft Teams (a workflow) and ntfy.sh the webhook address the service gives, as it is. For other services, see Details.
5. Press **Send a test and save**.

Result: the cell sends a test message first and saves the channel only if it arrives. From then on the same warnings go to the channel as to the admins' mail.

## Watch the cell from outside

A page inside the cell cannot tell you that the cell is down.

The cell calls a service outside every minute, and the service warns you when the calls stop:

1. In a service such as healthchecks.io or Better Stack, or in an Uptime Kuma on a machine outside this cell, add a check that waits for a call (there it is called check, heartbeat or push monitor). Let it wait 15 minutes, since an update of the platform is silent for a while. Copy its address.
2. Open Settings, `https://console.cell.example.com/me`, press **Where I reach you**, then **Channels**.
3. Under **If I go silent** press **Add a ping address** and paste it.
4. Press **Call it once and save**.

Result: the service warns you when the power, the server or the internet of the cell is gone, or when the cell stopped checking itself. The cell sends nothing but the call.

Or the other way round, the service asks the cell. This works only when the cell can be reached from the internet:

1. In an uptime service (UptimeRobot, Better Stack, or a script of your own), add a check of `https://api.cell.example.com/v0/health/public`.
2. Have it warn you on HTTP 503 or no answer.

Result: the service warns you when the cell is down and cannot warn you itself. The address needs no sign-in and answers one word, so it can stay public.

## Good to know

- An agent looks into every warning first. You are mailed when it asks you something or for a right, leaves you a to-do, leaves a change for your approval or cannot finish, when the app stops answering, when no agent finished within an hour (while your own assistant does the agents' work: by its next visit, a day at most), and when the warning is still there a day later. What it solved by itself is on Start, not in your mail.
- What lasts comes again once a week, by day and as one mail, while your data or the way to the cell is at risk: backups or a backup target that do not work, a certificate nobody renews, an address the naming service does not take, a disk past 75 percent. It says since when. What gets worse and stays so for some minutes does not wait for that: a certificate that ran out, a disk past 75 or 90 percent, no room left for the apps' files, a backup target that fails so long that the cell stops collecting each change for it. At night only what puts data at risk does.
- "Your cell has stopped looking after itself": the part that checks, repairs, backs up and updates has not finished a check for 12 minutes. Your apps keep running. Restart the cell's first machine; that helps most often. You hear once more when it has worked again for ten minutes. An update of the platform or planned work on a machine sends no such mail.
- Once a day the admins get a mail with the changes agents applied by themselves. A quiet day sends none.
- In an admin's quiet hours (18:00 to 08:00 unless they set their own in Settings), a warning that can wait is not mailed to them; the console holds it. An emergency comes at any hour: the cell itself needs attention, a machine fails, malware is found, or an app acts against its rules ([Tell the agents how you like it](https://get.eigen-platform.com/docs/guide/agents-and-you.md)).
- An app disconnected because it brings a malicious package is mailed at once, with what to do ([Deal with a malicious package](https://get.eigen-platform.com/docs/guide/malware.md)).
- Budget mails go to the person concerned ([Set budgets for AI](https://get.eigen-platform.com/docs/guide/budget.md)).
- Mail and each channel stand on their own: while one of them is down, the others still tell you, and it gets what it missed once it works again, for up to a week. The cell tries again after a minute, then less and less often, at least once a day; **Send a test** on a channel, or saving the mail settings, brings it within a minute. What comes late says so, and several messages come as one list. The cell remembers the admins' addresses, so it reaches you too while the sign-in is down. Nobody gets the same warning twice on the same way.
- With neither mail nor a channel, the console is all you get. Set one while something is wrong, and it tells you of that too.

## If it does not work

- A warning does not reach you: check in order that the account has a mail address (Team), that it is not your quiet hours (Settings), that the mail server works (Mail, **Sending** and **Delivery**), that the channel's **Send a test** arrives, and what the line under the finding says about who was told.
- "no admin has a mail address" under a finding: give at least one admin a mail address or a mailbox.
- "An admin gets no mail from the cell": the mail server refuses that person's address, or has put it off for a day, as with a mistyped domain. The other admins got the mail, this one did not. Correct the address under Team; the warning goes once a mail gets through or the address is another.
- "The channel ... takes no messages from the cell" or "The mail server takes no mail from the cell": nothing got through there for a day. The other ways told you. Send the channel a test, or add it again with a new address from the service; for the mail server, look at the login and address under Mail. What waited comes within a minute after that.
- Warnings go to an old or private address: change it in Settings, **Where I reach you**.
- The channel is not saved: the test message did not arrive. Check the address. A channel can reach only services on the internet, never one inside the cell.

## Details

- Other services: any service with a webhook takes its https address and gets the title and message as JSON. Telegram: `telegram://BOT_TOKEN@telegram?chats=@channel`. Matrix: `matrix://USER:PASSWORD@HOST?rooms=!ROOM:HOST`. Mattermost: `mattermost://HOST/WEBHOOK_TOKEN`. ntfy on your own server: `ntfy://HOST/TOPIC`. Gotify: `gotify://HOST/APP_TOKEN`. Pushover: `pushover://shoutrrr:API_TOKEN@USER_KEY/`. PagerDuty: `pagerduty:///INTEGRATION_KEY`. Also on the list: Rocket.Chat, Zulip, Pushbullet, Signal, Opsgenie, IFTTT.
- The address holds the service's token, so the cell keeps it as a secret and never shows it again. **Send a test** tries a channel later; **Remove** deletes it. Scripts use `listChannels`, `setChannel`, `testChannel` and `removeChannel`.
- A security mail says by name who did it, a person or an agent; a second factor reset counts too. What you did yourself is not mailed to you, and what was done to your own account reads "Your ...". Every reboot of a machine by itself is mailed. A cell without a mail server sends warnings to channels alone.
- The ping address is kept as a secret and never shown again: whoever knows it could make a dead cell look alive. The cell calls it with a plain GET after each check of itself, and only on the internet, never in its own network. The page says when the service last heard the cell, and what came back if it did not. After **Remove**, end the check at the service too. Scripts use `getPingAddress`, `setPingAddress` and `removePingAddress`.
- The daily mail lists each change: what was done to which app, by which agent, when and why, and how it ended, with a link to all changes. It goes by mail only, never to a channel.
- The public health address answers `ok` (healthy), `planned` (planned work on a machine explains a failure, which counts once the work ended; [Plan work on a machine](https://get.eigen-platform.com/docs/guide/planned-work.md)) or `degraded` (a problem is confirmed under the apps), all three with HTTP 200, or `down` with HTTP 503 when the cell stopped checking itself. No answer at all means the cell, its address or the network to it is down: treat it as down. The call is `publicHealth`.
