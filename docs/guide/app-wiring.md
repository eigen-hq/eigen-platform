> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# See what uses an app

Find out which apps, agents and assistants use an app, what it uses, and what breaks if it goes.

Apps lean on each other: a reporting tool reads the shop's database, a form tool sends what it collects to a wiki, people's assistants call an app's tools. Before you remove an app or a shared database, or when one app is slow, you want to know what talks to it.

Before you start: you need an admin role.

## See what uses an app

1. Open Apps, `https://console.cell.example.com/apps`, and open the app.
2. **How it is built** draws the app as it is: who uses it, the machine it runs on, its files and its database, what it talks to, and which ways lead outside. A line that moves says that it runs. Press **Everything it works with**; on a phone, then **Wiring**. **Breaks without** the app lists what needs it: other apps that call it, use its tools for their people or share its database, agents that work on it, and people whose own assistant calls its tools. Below, what the app itself uses: a shared database, a model, the platform.
3. Each line says how much in the last 7 days, such as calls, tool calls or busy minutes of the database. **declared** means the app's settings or the agent's name it, so it is there even when it was not used this week.

Result: what you would break by removing the app is the list under **Breaks without** it.

## Ask Ops

Ask Ops "what talks to payroll?", "what breaks if I remove the shared database?" or "which app floods the shop?". It reads the same numbers, over the last hour, day, week or month, and says them as they are.

## Good to know

- An app that is used only now and then may show nothing for a week. A declared line counts all the same.
- The numbers are counts, never content: the cell does not record what an app sends, which page it opens or what a tool was asked.

## If it does not work

- The list is empty: nothing uses the app and it uses nothing.
- **Everything it works with** is missing on an app's page: only admins and auditors see it.
- A call you expect is not there: the cell counts calls from one app to another through the cell's addresses. An app that reaches another by other ways is not seen.

## Details

- Measured: calls through the ingress from the pods of each app (each request's client address and route, kept 7 days in the log store, counted every minute), tool calls through the MCP gateway of each person's assistant and of each app that uses another app's tools for its people ([Let one app use another app's data](https://get.eigen-platform.com/docs/guide/app-uses-app.md)), the connections to a shared PostgreSQL database per app (every minute: how many are open, how many run a query), the actions agents took on each app and the tokens apps and agents used of each model. The counts are kept per hour for 35 days.
- Not measured: an app's own database, shared MariaDB and MySQL, and an address the cell ties to no app (shown as something else in the cell).
- For assistants and scripts: `getWiring` with `app` and `range` (1h, 24h, 7d or 30d). Admins and auditors read it; an agent working on one app reads only that app's links.
