> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Choose who can open an app

Limit an app to some groups, departments or single people, open it to everyone who works here again, or choose from where it opens: anyone, only people signed in, or only your company's network.

Every app has a list of who may open it. At first that is everyone who works here. Narrow it to groups, or to single people, when an app is for some only. To give a single app to someone who does not work here, such as your tax adviser, see [Let someone in from outside](https://get.eigen-platform.com/docs/guide/guests.md).

Before you start: you need an admin role. For a whole department or team, have its group first ([Sort people into groups](https://get.eigen-platform.com/docs/guide/groups.md)); a single person needs none.

## Limit an app to groups or single people

1. Open the app's page from Apps, `https://console.cell.example.com/apps`, and find the card **People**.
2. Press **Change access**.
3. Under **Who**, pick the groups, or **Everyone who works here**; the faces below show who may then go in. A group can be a plain group, a department or a team.
4. For one person, choose their name under **+ Person**. They stand beside the groups by name; press the name to take them out again.
5. Press **Save**.

Result: people get the new access at their next sign-in. Single people come and go at once when the app has some already. A person the rule turns away sees a page of the cell and never reaches the app.

To open the app to everyone again, press **Everyone who works here** and save that.

## Choose from where an app opens

Each app opens from one of three places. Use it to keep the payroll app inside the office, to make a wiki public, or to put the cell's sign-in in front of an app that has none.

1. Open the app's page from Apps, `https://console.cell.example.com/apps`. **From where** under **How one gets in** says from where it opens now.
2. Under **People**, press **Change access**.
3. Under **From where it opens**, pick one:
   - **Anyone**: everyone who reaches the cell's address, on the internet too. The app's own sign-in, if it has one, still asks. An app without one is then open to anyone with the link.
   - **Only people signed in to the cell**: the cell's sign-in stands in front, and the groups you picked decide.
   - **Only from your company's network**: only devices in your office network and devices that joined the cell's network get through; anyone else is turned away. The app's sign-in stays.
4. Press **Save**.

Result: once the change ran, the app answers only from where you chose. The app keeps running, and its data stays as it is. To go back, choose the earlier one the same way.

For more than these three, such as single countries, your offices or one part of the app, press **Finer: countries, places, parts of it** there ([Say who reaches an app and where it connects](https://get.eigen-platform.com/docs/guide/reach-rules.md)).

The same choice is on Network, under **How it is reached** ([See who gets in and what leaves](https://get.eigen-platform.com/docs/guide/in-and-out.md)).

## Read the rule

The card **People** on the app's page says the rule, and who of these people came in the last 30 days:

- "Everyone who works here": no group is set. This includes people without any role in the cell, which is most of your staff, and leaves out people from outside.
- Names of groups and people: only members of those groups, and these people.
- **From outside**: the people from outside who were let in to this app, whatever its groups.
- "Only <name>": a personal app of that person ([Run an app just for yourself](https://get.eigen-platform.com/docs/guide/personal-apps.md)).
- "Anyone with the address": an open app. It cannot be limited to groups, so there are no groups to pick. To limit it, first let only people signed in to the cell open it.

## Good to know

- Members of a department's teams get the department's apps too. A team gets its own apps.
- People already signed in to an app keep its session until it runs out. To cut someone off at once, lock their account and end their sessions ([Remove a person, or restore them](https://get.eigen-platform.com/docs/guide/remove-person.md)).
- Each app has one of three ways in, shown on its page and catalog tile: "Behind your cell's sign-in", "Sign-in with your cell account" or "Open to anyone with the link". Anything that must stay private needs the cell's sign-in or the app's own login.

## If it does not work

- A person gets the cell's page instead of the app: they are not in a picked group, nor picked themselves. Press **Change access** and choose them under **+ Person**, or add them to a group that opens it. Someone from outside opens only the apps picked on their sheet.
- The new rule does not apply, and everyone still opens the app: the change still runs or failed. Open it under Changes, `https://console.cell.example.com/changes`.
- A person signed in to the cell cannot reach an app that signs in with cell accounts: ask them to sign out of the app and in again.
- A person sees a bare "Forbidden" instead of an app open only from your company's network: their device is neither in the office network nor in the cell's network. Have them join the cell's network with the Tailscale app at `mesh.cell.example.com`, or open the app from the office. The network sleeps while no device is in it: the first one waits up to a minute.
- "answers the internet past its web address": the app takes ports, names or calls of its own, which reach it past its web address. The limit to your company's network covers only the web, so the cell refuses it. Take those away in its setup first, or let only people signed in to the cell open it.
- "cannot stand behind the cell's sign-in": the app's own programs on phones and computers sign in by themselves, and the cell's sign-in in front would turn them away. Open it only from your company's network instead.

## Details

- Who decides: admins on everything. A manager decides on updates, restarts and restores of an app open only to their departments and their teams, and on a change of its groups while the groups before and after stay within their departments. An app open to everyone is no department's. A manager also decides a narrower reach of such an app; opening it wider, from where it opens, waits for an admin. Installs, removals, ports, extra names and new deploys wait for an admin. A manager sees such a change as "Waits for an admin" and can only read it. Auditors and viewers see the rule and decide nothing.
- From where it opens: any app with a web address. A personal app always keeps the cell's sign-in. An agent proposes it with `setReach` (Ops does when you ask "make the CRM company-network only"); a change that lets in nobody new, such as **Only from your company's network**, applies itself, and one that opens an app wider always waits for a person.
- Your company's network: every device in the cell's network. A cell on your own servers, in your office network, also lets in the private addresses there (10.x, 172.16 to 172.31, 192.168.x and their IPv6 kind) and the IPv6 network its machines sit in. On a cell with a public address, such as one we host, devices in your office get in through the cell's network.
- **Anyone** on an app behind the cell's sign-in that is limited to groups lets everyone in: the change drops its groups and says so.
- An admin's assistant or script sets the rule with `setAccess`, and it holds at once: `groups` is the whole list, `people` lets single people in and out and leaves everyone else as they are. The platform keeps those people in a group of the app's own, which stands nowhere as a group. An agent opens an app at once when you ask for it and name the group; what it comes up with itself waits for you.
- The cell's sign-in in front: a sign-in page at `auth.cell.example.com` before the app, with the cell account's name, password and the code from the phone if the sign-in rules ask for it. The session lasts 24 hours. It suits apps without accounts of their own and is the only way for a personal app.
- Sign-in with cell accounts: the app has its own sign-in screen with a button for the cell's account, and keeps its own roles. Apps with phone and desktop clients use this way ([Use apps on phones and computers](https://get.eigen-platform.com/docs/guide/phones.md)).
- Open: anyone with the link, as for a public page or a form. Who may do what inside an app with its own user list is that app's setting.
- Open ports and extra names skip the cell's sign-in, because they are for devices and programs that cannot sign in through a browser, so an admin approves each one ([Open a port for an app](https://get.eigen-platform.com/docs/guide/ports.md)). An app behind the cell's sign-in cannot have an extra name.
- Sign-in rules, the code from the phone and app passwords: [How people sign in](https://get.eigen-platform.com/docs/guide/sign-in.md).

For more than these choices, such as only your offices, a path open to anyone, or a partner's server on one port, see [Say who reaches an app and where it connects](https://get.eigen-platform.com/docs/guide/reach-rules.md).
