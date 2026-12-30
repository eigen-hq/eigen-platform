> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Say who reaches an app and where it connects

Rules in your own words: open an app only from your offices, let a partner's server reach one port, keep an app to the few services it needs, keep a country out, close a path to everyone but some places.

Every app has a reach ([Choose who can open an app](https://get.eigen-platform.com/docs/guide/access.md)) and reaches what it needs. When that is not enough, give the app a door of its own: pick who gets in, or say it in your words and an agent turns it into rules the cell holds. An app without rules works as before.

Before you start: you need an admin role. For places such as your offices, have their internet addresses at hand (your internet provider's contract or router shows them).

## Name your places first

A place is a name for a list of addresses: "Office Berlin", "Accountant", "Partner Acme". Rules name places, so when an office moves to another provider you change the place once and every app follows.

1. Open the page of an app from Apps, `https://console.cell.example.com/apps`. Under **How one gets in**, press **From where**, then **Places**.
2. Press **Add a place**, give it a name and its addresses, one per line.
3. Press **Save**.

Result: every app's rules can name it. Each place shows which apps do; one a rule names cannot be removed. Or ask an agent: "make a place Office Berlin with 203.0.113.0/28". It proposes the place, and you approve it in its task.

## See and change the door

1. Open the app's page and under **How one gets in** press **From where**. The picture shows where visitors come from, each place, country and the rest of the world, and at the wall whether they get in, sign in first or stay out. An app with ports or rules for a part of it has a picture for each.
2. Under **Test access**, pick a person and a place: "Would Lea get in from France?" The cell answers yes or no, and **Why?** shows the rule that decides. Nothing is sent to the app.
3. Pick what to change, such as "Only from some countries", "Only for some people", "Only from an office" or **Block someone**, and press **Save the rule**. For where the app itself connects, pick **Only to some servers** or **Never to somewhere**.
4. The picture now shows how it would be, as a draft. Ask it again, then press **Save**, or **Cancel**.

Result: the new rules hold in a moment. An undo of the change, under Changes, `https://console.cell.example.com/changes`, restores the door as it was.

Auditors see the door and may ask it; only admins change it. A personal app has none: only its owner opens it.

## Ask in your words

Write it under the picture and press **Work it out**, or tell an agent anywhere. Some examples, and what happens:

- "The payroll app opens only from our office and the accountant's." Everyone else gets a refusal before the app answers.
- "Our partner's server reaches the CRM's API port; nobody else does." The port takes connections from the partner's addresses only. The app then runs on the cell's first machine, the one that sees who connects.
- "The CRM may only talk to its mail provider and its payment provider." It reaches those addresses on their ports and nothing else on the internet or in the cell's other apps; the cell's own services it needs stay.
- "Close the wiki to everyone but our two offices, and keep /public open to anyone." The agent writes the rules, checks each case with the platform ("would a visitor from a cafe reach /docs? and /public?"), shows you the answers and applies them.
- "Everyone who is not in the office signs in first." Office people go straight in, the rest meet the cell's sign-in.
- "At most 20 requests a minute for visitors outside our offices." Past it they read that they should wait.
- "Block everyone from country X, except our partner there." Visitors whose addresses are registered in X read that the page takes no visitors from their country; the partner goes in.
- "The shop opens only for visitors from Germany, Austria and Switzerland."
- "The CRM may only talk to api.stripe.com and our mail provider's smtp.example.com." It reaches those servers and nothing else outside.

A rule that only keeps people out, or keeps an app from places, applies by itself when an agent sets it. One that lets more people in, or lets an app reach more, waits for an admin under Changes, `https://console.cell.example.com/changes`. "Only from the office" on an app behind the cell's sign-in is such a rule: office people then go straight in without signing in. To keep the sign-in, ask for "only from the office, signed in", which applies by itself. Every change goes to the change log and can be undone like any other.

## Limit how much

Under **From where**, **How much** holds two things for the app:

- What one visitor may do: press **Add a limit**, say for which part (`/` is the whole app), how many requests a minute or a day, and how large an upload may be. Press **Add it**, then **Save**.
- How fast it sends to the internet, all visitors together. A pick is a change that waits for approval.

## When it gets too much

When far too many visitors or crawlers come at once, open **If it gets too much** under **From where**, pick for how long and press **Check every visitor**. Each browser then solves a small sum before it gets in, which people hardly notice. It applies at once and ends by itself; **Stop the check** ends it earlier. The app's page says so while it runs. The cell turns it on by itself in a flood ([How the cell protects itself](https://get.eigen-platform.com/docs/guide/protection.md)).

## How the rules decide

1. A rule that keeps someone out always wins, also for every path below its own. A rule for /admin holds for /Admin and every other way to write it, too.
2. Of the rules that let people in, only those of the most specific path or port count: the wiki's /public rule decides for /public, the rule for the whole wiki for the rest. One of them that fits lets the visitor in; if none fits, they stay out.
3. Without rules that let people in, the app's reach decides, and outward what it needs.
4. Limits and the visitor check add up.

A rule by country holds for the addresses registered in that country: "only from Germany" means only addresses registered in Germany. That is where the address's network is registered, not where the person sits: someone abroad on a VPN, or a German company's server at a cloud provider registered in another country, counts as that other country. The cell looks addresses up in free public-domain data (IPtoASN), which it fetches only while a rule names a country and checks once a day. The page a visitor kept out by country reads says so. An address the data knows no country for is kept out by "only from Germany" and let in by "everyone but country X". A country lets people in or keeps them out; how they get in (sign-in, groups, limits) is decided by place, address or group.

An app with rules by server name gets a small relay of its own: when it looks one of those names up, it is sent to the relay, which passes the connection on only to the servers the rules name. This works for connections that start encrypted (HTTPS, IMAPS on 993, SMTPS on 465), not for ones that start in clear (SMTP on 587, IMAP on 143): for those, name the provider's addresses or its encrypted port.

The cell's own count as being in every place and pass every deny and limit: its health checks, and the devices in its mesh, which arrive through its own router. They still sign in where a rule asks for it. The app's extra hosts are not covered by the rules yet and keep the reach they had. An app the rules open only by where people are, with no sign-in, is not worked in through the platform, since the platform reaches it from inside the cell.

## What the cell refuses, and why

The cell checks every rule before anything is recorded and says what would work instead:

- A port sees addresses, not people: no sign-in, limit or visitor check in front of a port.
- The sign-in lets people in; it never keeps some out ("everyone but the interns").
- A rule that holds for nobody, one that a deny makes pointless, or rules that would lock everyone out, the admins too.
- A country cannot choose the way in ("sign in from X, straight in from Y" from the same place), and a port sees no countries.
- A server's name can only be let through, never kept out ("everything but example.com"): keep a server out by its addresses. Names inside the cell, and UDP, are not taken.

## Details

- In words: `getReachRules` says an app's rules as the cell holds them, each line with the rules it comes from, and one step deeper the addresses and steps the cell sets.
- Would this pass: `checkReach` answers for a visitor (an address, a person, or the mesh, and the country they come from; without one it looks the address up and says the country it is registered in) at a path or port, or for a server or place the app connects to, which rule decides and what stands in front (the setup guard, an attack, the bans). It takes rules to try before they are set.
- Setting them: `setReachRules`. A rule has a name in words, in or out, an effect (allow, deny, signIn, limit, check), a path or a port, and conditions: signed in, groups (a department's teams count), people, the company network, the mesh, places, addresses and countries; outward the internet, the cell's other apps, places, addresses and server names with their ports.
- Places: `listPlaces`, `setPlace` (an agent's call is a proposal), `removePlace` (only once no rule names it).
- Underneath, web rules become routes of the ingress that take each visitor by the address of their connection, ports and outward rules become the cell's network rules. A country becomes a check of the visitor's address by the platform before the route lets them on; a server name, the app's relay.
