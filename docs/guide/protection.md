> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# How the cell protects itself

What the cell does on its own against attacks from the internet and against spam or floods from inside, and what you decide.

Every cell reachable from the internet is scanned by bots within hours. The cell keeps them out by itself, and it also keeps its own apps and mailboxes from harming others when someone takes one over. All of it is on from the start; you never need to set anything. You decide only when the cell holds something back that may be wanted, such as a newsletter.

## What comes in

- Bans: The cell watches every request to its addresses. An address that scans for weak spots (`/wp-login.php`, `.env`, known attacks), guesses passwords or crawls far faster than a person reads is refused for 4 hours, by itself. The visitor sees a page that says why.
- Mail: The mail server refuses an address for an hour after 100 wrong passwords in a day, and for a day when it probes the server or guesses mailboxes. It never refuses the cell's own apps or your office's addresses.
- Web firewall: Requests that attack known weaknesses of web apps are stopped before they reach the app. Only that one request is refused, not the visitor: they read that it did not go through and what to do. If it hits a colleague with harmless text, they sign in again, wait a minute and send it once more. What a program writes to the cell's models, tools or agents passes at any length.
- Limits per visitor: For a page that costs money or effort, such as speech-to-text on your website, you or an agent say in words how much one visitor may do ("at most 10 a minute and 100 a day, recordings up to 60 seconds"). Past it the visitor reads that they should wait. The app's page shows them under **From where**, **How much**.
- Under attack: When a crawler storm or a flood hits one app, an agent, the cell itself or you (**From where** on the app's page) switch the app to a visitor check: every browser, and every crawler that poses as one, solves a small sum once, invisibly, before it gets in; most crawler storms stop there. You hear of it, and it ends by itself.
- AI features: Each app may spend a set amount of model tokens a day; a script that abuses an app's AI feature stops there, and an agent looks at which page draws it.

The cell never bans its own machines, your office's addresses, or an address someone signed in from in the last day; a new address joins within a minute of the sign-in. Working in the console never counts as crawling, however fast someone goes through its pages. A whole office behind one address never meets any of this.

## Spam reputation lists

Incoming mail is filtered by its content, SPF, DKIM, DMARC and the malware scan. A reputation list adds what others know: addresses and domains that send spam. The cell asks none until you switch one on, because most lists allow only some uses and every question leaves the cell. Read the terms below and turn on only what your company's use allows; your account with a list may allow more than its free use. On Security, under **Protections**, press **A list** beside **Asked about spam**, pick the list, read its terms, enter its key if it takes one, and press **Turn it on**. Or ask an agent, such as "turn on Spamhaus with our Data Query Service key"; you approve it and enter the key yourself.

- Spamhaus ZEN (`zen.spamhaus.org`, addresses) and Spamhaus DBL (`dbl.spamhaus.org`, domains): free only for non-commercial use at modest volume, and never through a public DNS resolver, which Spamhaus refuses. A company's mail is commercial use.
- Spamhaus's Data Query Service (`zen.dq.spamhaus.net`, `dbl.dq.spamhaus.net`): takes the key of your Spamhaus account. The free account is for non-commercial use at modest volume; a company's mail needs a paid one.
- SpamCop (`bl.spamcop.net`, addresses): publishes no terms of use for its list; read its page before you turn it on.
- SURBL (`multi.surbl.org`, domains): free for an organisation with fewer than 1,000 people or 250,000 mails a day, never for a provider that filters mail for others.
- URIBL (`multi.uribl.com`, domains): free only for non-commercial use at fewer than 100,000 queries a day.
- Any other list that answers the standard way (RFC 5782) works too: name its address. The cell does not know its terms, so read them first.

A listed sender's address adds 4 to a mail's spam score and a listed domain in it 4.5; mail is spam from 5, so a listing alone rarely decides. The same lists are asked about the cell's own address in the daily mail check.

## What goes out

- Mail limits: Each sender sends at most 100 mails an hour and 500 a day. Past that, the rest waits in the queue and goes later; nothing is lost.
- Holding a sender: A mailbox that suddenly sends far more than usual, whose mail bounces a lot, or that sends more while the cell is on a blocklist, is held: its outgoing mail waits, mail to it still arrives. You get one item in your inbox: release it if it was wanted (a newsletter), or lock the mailbox if someone took it over.
- Bandwidth: Each app sends out at most 50 Mbit/s, so an app someone took over cannot flood others. An app that needs more gets it under **From where**, **How much**. A new number starts the apps anew, so those that run take it on in the next update window, usually at night; one app you change under **From where** takes it at once.
- Fan-out: An app that reaches more than 1,000 servers on the internet in a minute is disconnected from the network at once, as a scan or a flood does that and an app at its work does not.

## What you decide

- Lift a ban of an address that should get in: on Security, press **Blocked**, open who is blocked now and press **Give access** beside it ([See whether you are protected](https://get.eigen-platform.com/docs/guide/security.md)). Or press **Your office** beside **Always gets in** and add its address, so it is never refused.
- Release or lock a held sender, or hold one yourself: on Mail ([Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md)).
- Give a sender a limit of its own, such as a newsletter to 3,000 people a month: on Mail, press the sender.
- Loosen or turn off a protection: on Security, press **Protections**: it draws a wall around your servers with a gate for each protection and the switch in the gate. What it stops stands in front of a closed gate and walks through an open one, and a limit is a number beside the gate. Press a gate's name to read what it does. Before one opens, the cell says in plain words what could go wrong; **Undo** closes it again. While one is open, it is amber, the picture of the layers has a gap, and the agent proposes closing it. If a hosting provider runs your cell, some protections keep a ceiling it sets and stay on.

Ask an agent in your words, such as "why is the cell banning 203.0.113.7?" or "our newsletter goes to 3,000 people on the first of each month".

## Details

- The overview: `getProtection`; the settings: `setProtection` (an agent's call is a proposal an admin approves). Its fields are bans, appSec, communityBlocklist (the CrowdSec community's list of attackers, off by default), office, mailHour, mailDay, mailHold, bandwidth (Mbit/s), fanOut (servers a minute), aiDay (tokens per app a day), reputation (the reputation lists by their zone, none by default) and reputationKey (the key of a keyed list, which only a person enters; the answer says only whether one is set). 0 or false switches one off; an empty reputation switches every list off.
- Reputation lists: the mail server takes them within 10 minutes, the daily check within the hour. A keyed list is asked as `<address>.<key>.<zone>`; one key serves every keyed list, and a change that adds a keyed list needs the key entered again, so it never goes to a list it was not entered for. A list that refuses the cell (a public resolver, past its limit, a wrong key) shows as not answering, never as clear.
- Bans: `listBans` (reason, evidence, until), `liftBan` (admin). The detection is CrowdSec in the cell; a ban lasts 4 hours. The mail server's own are not in this list; they end by themselves, and it takes your office's addresses (**Your office** beside **Always gets in**) within 10 minutes.
- Web firewall: it reads the first 1 MiB of a request and up to 10,000 values in it, and refuses one with more values with `403`. It does not read what is sent to `models.<domain>`, `mcp.<domain>` and the agents' A2A addresses; the key of each call is checked there. An address someone signed in from in the last day is not checked.
- Limits per path of an app: `setRouteLimits` (per minute, per day, largest upload). A tighter limit from an agent applies itself; a looser one waits for an admin, unless somebody asked for it in words ("take the limit off the wiki"). The ingress forgets a visitor who paused longer than the gap between two allowed requests (about 15 minutes for 100 a day), who then starts afresh; a script that keeps calling stays held.
- Visitor check: `setUnderAttack` (on or off, paths, minutes; it ends by itself). The cell's own flood rule turns it on for an hour when an app gets more than 50 requests a second over five minutes and ten times its usual rate.
- Mail: `listMailSenders`, `holdMailSender` (agents too), `releaseMailSender`, `lockMailSender`, `setSenderLimit`.
- Bandwidth per app: `setAppBandwidth`; 0 takes the cell's own.
- Volumetric floods that fill the line to the cell are filtered by the hosting provider before they reach it.
