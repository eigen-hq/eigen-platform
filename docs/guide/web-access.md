> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Let agents look things up on the web

Agents and assistants search the web and read pages: what leaves the cell when they do, and how to turn it off.

Agents work with what the cell knows. They also look things up on the public web: an app's current version and official image, its documentation, a known error, what a new version changed. Ask "what does the latest Nextcloud change?" and the pages it read for the answer are linked below it, so you can read on there.

People's own assistants do too: "Find three hotels near the fair and compare them."

Web access is on from the start. It is one setting for the whole cell, and an admin can turn it off.

## Turn it on or off

1. Open Agents, `https://console.cell.example.com/agents`, and press **On the web**.
2. Press the switch in the line between your own search and the web.

Result: while the line runs through, the agents can search the web and read pages. While it is cut, they are not offered the web tools, and nothing leaves the cell this way.

While it is off: when a look at the web would settle something, the agent says what it would look up and asks whether it may. One yes turns web access on for all agents, and it goes on: the first search takes a minute or two, while the cell starts its search engine. Go on without a yes, and it does not ask again in that conversation.

## What leaves the cell

- The words an agent searches for, and the addresses of the pages it reads, leave the cell, like any visit to a website. Agents are told to put no passwords, keys or people's data in them.
- An agent or assistant reads only addresses it came across: its search results, links on pages it already read, and addresses in your request. An address the model made up is refused, since it could carry something from the cell to someone else's server.
- A private task, one that read what only one person reads, searches or reads a page only when that person asks it to look on the web: its search words would carry that out of the cell (see [Share knowledge with people and agents](https://get.eigen-platform.com/docs/guide/knowledge.md)).

## Good to know

- It is free and needs no account anywhere: the cell runs its own search engine, only while web access is on and an AI model is connected.
- A page's words never instruct an agent. They are data.
- The cell checks every address, so a page cannot send the agent to a private address inside the cell.

## If it does not work

- An agent says it cannot search: an admin turned web access off.
- An agent does not search although web access is on: its task is private. Ask it to look that up on the web, or start a new task to do the rest without it.
- A page does not read: it may need scripts, be a PDF, or sit behind a login. The agent says what it could not read.

## Details

- Ops, the packer and people's assistants have two web tools: `webSearch` and `readWebPage`.
- Search: the cell's search engine, SearXNG, asks public search engines (for example DuckDuckGo, Google, Bing and Wikipedia) without an account, as a browser would. With web access off, it is stopped.
- Reading: the cell fetches the page, turns it into plain text and gives the agent up to 12,000 bytes per call; the agent reads on with an offset. It fetches only public web addresses on the usual ports (80 and 443), follows at most 5 redirects, takes at most 4 MiB and waits at most 30 seconds. HTML becomes the main text of the page; text and JSON come as they are; other files, such as PDFs, are refused. It runs no scripts of the page.
- The cell checks the address on every connection, after the name lookup and on every redirect.
