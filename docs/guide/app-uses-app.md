> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Let one app use another app's data

Let an app read and write in another app as the person using it, for the groups you choose: the invoice app reads the CRM's customers, for Sales only.

Apps in the cell cannot reach each other on their own. You can let one app use another, the way a person's own assistant does: as the person signed in, with that person's rights in the other app, and only for the groups you choose. For example, the invoice app may read the CRM's customers, for Sales only. When someone in Sales works in the invoice app, it reads the CRM as that person and sees only what that person may see there. For anyone else, the invoice app gets nothing from the CRM. The cell never reads the data itself.

Before you start: you need an admin role. The app that uses the other one needs its own sign-in with cell accounts, and the other app must offer tools to assistants (MCP). The app's page tells you when one of them is missing.

## Let an app use another

1. Open the app that should use the other one from Apps, `https://console.cell.example.com/apps`, and under **How one gets in** press **Acts in people's names**.
2. Press **Let it use another app**.
3. Pick the app, and pick the groups to allow it for. A department brings its teams with it. If you pick no group, it works for everyone who may open both apps.
4. Press **Save**. The change under Changes, `https://console.cell.example.com/changes`, says which app it uses and for whom.

Result: once the change runs, the app reaches the other one for those people. The app's page lists it under **Other apps, as the person**. The other app's page lists who uses it.

Some apps from the catalog name the apps they work with, such as Eigen ERP with a CRM. Their page then says **Not in the cell** until you install the other one, and from that day on the two work together without a step of yours.

You can also ask Ops on the page of the app that should use the other one, in your own words, for example "let this app read the CRM's customers, for Sales only". Ops does it with `setAppTools`, since you asked for it; when it suggests one itself, you approve it.

## See who reaches an app's data

- On Network, `https://console.cell.example.com/in-and-out`, press the app. Under **Who can open it**, each app that reaches it for people is listed, with the groups.
- On the app's own page, **Acts in people's names** lists the apps that use it.

## Take it away

1. Open the page of the app that uses the other one, and open **Acts in people's names** under **How one gets in**.
2. Press **Take away** next to the other app.

Result: from the moment the change runs, the cell refuses the app any call to the other app. People keep using both apps as before.

## If it does not work

- "... cannot use other apps' tools": the app signs people in through the cell's login, so it holds no token of theirs to hand on. Ask the app's makers for a sign-in with cell accounts (OpenID Connect).
- "... offers no tools to other apps": the other app has no MCP server, so there is nothing to call. Ask Ops whether one exists for it.
- The app finds nothing in the other app for someone: that person may not open the other app, or is not in the groups you chose. Check **Who can open it** for both apps on Network.
- The app needs the other app while nobody is signed in, such as a nightly sync: this does not cover that. The app acts only for a person who is signed in.

## For an app's maintainer

The manifest field `access.appTools`, the token exchange and the address of the tools are in the app manifest reference of the platform's repository.
