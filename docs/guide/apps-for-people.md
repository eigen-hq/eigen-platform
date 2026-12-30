> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# See what an app does in people's names

Some apps act as the person using them: their tools through people's own assistants, and calls to the platform for the person signed in. See and narrow both.

An app can act as the person who uses it, with that person's rights and no more. Two ways exist, and an app's page shows both under **Acts in people's names**:

- Its tools, through people's own assistants: a person asks their assistant (Claude, ChatGPT, ...) to do something in the app, such as comment on a presentation. The MCP gateway hands the app a signed token of that person, so the app checks who it is itself. The cell's agents work in it the same way for the person who asked them, and never for anyone else.
- Calls to the platform for the person signed in: the app asks the platform for something on behalf of whoever is signed in to it, for example the list of apps that person may open, to show them a launcher. It may ask only for what its manifest lists. The platform refuses it everything else, and the person's own rights apply on top: an app never gets more than the person has.

An app where staff ask for software also hears when a request of theirs changes: only that it changed and whose it is. It reads the rest as that person.

An app may also use another app's tools for the person signed in to it, for the groups an admin chose. The same section shows that path, and on the other app, who uses it ([Let one app use another app's data](https://get.eigen-platform.com/docs/guide/app-uses-app.md)).

Before you start: you need an admin role to change the list.

## Before an install

An app an agent or a colleague proposes waits for an admin under Changes, `https://console.cell.example.com/changes`. Its plan lists what the app gets, in plain words, among them "Asks the platform for the person signed in to it" with each thing it asks for. Approve it only if that fits what the app is for. A wiki that shows "your apps" in its sidebar needs `listMyApps`; it has no reason to read the change log.

## See and narrow the list

1. Open the app's page from Apps, `https://console.cell.example.com/apps`, and under **How one gets in** press **Acts in people's names**.
2. Each thing the app asks the platform for has a line in plain words; the call itself is under **Show for technicians**.
3. To take one away, press **Take away** next to it. Once the change ran, the platform refuses the app that call.

Result: the app keeps working for everything else. If it needed the call, it shows its own error where it used it; ask the app's maintainer whether it still needs it.

## For an app's maintainer

The details of the token the app gets from the gateway open under **Acts in people's names** on the app's page. The full contract, with the token's claims, the exchange request and the manifest field `access.platformApi`, is in the app manifest reference of the platform's repository.
