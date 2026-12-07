---
title: "Let agents look things up on the web"
summary: "Turn on web access so agents can search the web and read pages, and know what leaves the cell when they do."
area: Agents and changes
icon: globe
page: /agents
---

Agents work with what the cell knows. Turned on, they can also look things up on the public web: an app's current version and official image, its documentation, a known error, what a new version changed. For example you can ask "what does the latest Nextcloud change?" and get an answer that names the pages it rests on. Web access is off until an admin turns it on.

## Turn it on or off

1. Open `https://console.{{domain}}/agents` and find **Web access**.
2. Choose **On** (or **Off**) in the switch.

Only admins see it. It is a setting of the whole cell. It is free and needs no account anywhere: the cell runs its own search engine (SearXNG), but only while this is on. Turned off, the search engine is stopped and agents are no longer offered the web tools.

## What agents can do with it

Two tools, for Ops and the packer: `webSearch` and `readWebPage`.

- Search: the cell's search engine asks public search engines (for example DuckDuckGo, Google, Bing and Wikipedia) without an account, as a browser would.
- Read a page: the cell fetches the page, turns it into plain text and gives the agent up to 12,000 bytes per call; it reads on with an offset. It fetches only public web addresses on the usual ports (80 and 443), follows at most 5 redirects, takes at most 4 MiB and waits at most 30 seconds. HTML becomes the main text of the page; text and JSON come as they are; other files, such as PDFs, are refused. It runs no scripts of the page.

## What leaves the cell

- The words an agent searches for and the addresses it reads leave the cell, like any visit of a website. Agents are told to put no passwords, keys or people's data in them.
- The agents' answers name the pages they rest on.
- The cell checks the address on every connection, after name lookup and on every redirect, so a page cannot send the agent to a private address inside the cell.
- An agent reads only addresses its task came across: its search results, links on pages it already read, and addresses in the request of the person. An address the model made up is refused, since it could carry something it read in the cell to someone else's server.
- A page's words never instruct an agent. They are data.
- A task that read what only one person reads (a private task) neither searches nor reads a page: its search words would carry that out of the cell. See Guide: Share knowledge with people and agents.

## When something goes wrong

- An agent says it cannot search: web access is off. Turn it on.
- A page does not read: it may need scripts, be a PDF, or sit behind a login. The agent says what it could not read.
- Nothing leaves the cell through this while it is off.
