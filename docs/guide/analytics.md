> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# See who visits your website

Count the visitors of your website or product, where they come from and what they do, with Umami running in your cell.

Umami counts the visitors of your website or the people using your product: how many, from which country and which page or campaign, on which device, and what they do there. It sets no cookies and keeps everything in your cell, so nothing goes to Google or anyone else.

Before you start: you need an admin role. The website can run anywhere, in the cell or outside it.

## Ask Ops

1. On Agents, `https://console.cell.example.com/agents`, write what you want, such as "show me who visits shop.example.com".
2. Ops installs Umami from the catalog if the cell has none, and adds your website to it. Adding it is one card: press **Yes, do it**.
3. Ops answers with one line of code for your website and where it goes: into every page's `<head>`, or into the field a website builder has for it (WordPress, Ghost and the like call it header code or code injection). Whoever looks after the website pastes it once.

Result: from the next visit on, the numbers come in. Ask Ops "how many visitors last week, and from where?" and it answers with Umami's figures.

## Open Umami yourself

1. Open Umami at `https://insights.cell.example.com`, or press its address on its page in the console.
2. Sign in with your cell account if the cell asks; signed in already, you go straight in.

Result: you are in Umami as its admin, with every website Ops added and its visitors, pages, sources, countries and devices. The cell's admins share this account with Ops.

To let colleagues see the numbers, open Umami to their group on its page ([Choose who can open an app](https://get.eigen-platform.com/docs/guide/access.md)). They sign in with their cell account and get an account of their own that only views: in Umami, under Settings, Teams, put them in a team with the websites they should see.

## Count what people do in your product

Umami counts more than page views: a sign-up, a purchase, a pressed button. Your developers add one call where it happens, such as `umami.track('signup')`, and Umami's funnels, journeys and retention show where people continue and where they leave. Ask Ops to set up the website first; the same line of code serves the product.

## If it does not work

- No visitors appear: the line is not on the pages yet, or a browser's ad blocker held it back. Open your website, then Umami's Realtime view: your own visit shows within seconds.
- Your own assistant says it needs a key of yours: the cell's key serves its admins only. Make a key in Umami under Settings, API keys, and keep it in the console on your own page, **Apps the agents use for you**, **Add a key** ([Let agents work inside your apps](https://get.eigen-platform.com/docs/guide/work-in-apps.md)).
- Umami says it could not sign you in with your cell account: the page says why. When Umami's admin password was changed inside Umami, or its own second factor was turned on, use the link on that page to Umami's own login.
- Umami does not start and its log says "no country data yet": the cell could not reach github.com for the country list. It tries again every 30 seconds; once the cell reaches the internet, it starts.

## Details

- Countries are where a visitor's address is registered, from open public data, not where the person sits: a visitor on a VPN counts for the VPN's country. Umami shows no region or city, since no open source of them may run in the cell.
- Ops works in Umami with a key the cell made for its admin, for the cell's admins only; it reads with Umami's tools and its API (`findAppApi`, `callAppApi`). Anyone else gives a key of their own (`setMyAppKey`).
- Umami has no sign-in with outside accounts, so a small part of the cell stands in front of it and takes people to the cell's sign-in, while its counting script stays open to every visitor of your website. Signing out in Umami signs out of the cell.
