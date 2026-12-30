> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# See how your apps fit together

One picture of the cell: which app runs on which server, what it needs, what reaches the cell from outside, what fails with a server, and how much went over each line.

The Map, `https://console.cell.example.com/map`, shows the whole cell as it stands. At the back is the sign-in everyone comes through. Before it stand your servers, each as wide as its memory, with the apps that run on it, and people's assistants and own apps as one tile per server. In front are the services the apps share: databases, Knowledge, the tools agents and assistants use, storage, mail and AI, as far as an app uses them. Outside stands what the cell talks to: the internet, your company's network, the AI providers, the mail world and the place your backups go to.

Before you start: you need an admin role.

## See what belongs together

1. Open the Map. A red dot is an app that is down, a server in dashes does not answer.
2. Point at an app, a service or something outside, or press it. Its ways light up, the rest steps back. A pressed one shows under the picture what it is wired to and what ran there: the services it uses, the apps it calls, what it reaches outside.
3. From there, open its page (the app, or the page of the service: Databases, Storage, AI), or press **Ask about it** to ask an agent what depends on it. A double click in the picture opens the page at once.
4. Press **Show all** to see all of it again. Under the picture then stand the same servers, apps and services to press.

Each line is a fact the platform knows: what an app's manifest asks for, what the cell measured, how people get in. A line says that two things are connected, not how much goes between them: for that, see **Data flow** below. The one under your pointer says what it joins and how much the cell measured on it. A line from app to app means one uses the other: it calls it, shares its database, or uses its tools for the person signed in. An app without a line to the sign-in is open without it.

## See what fails with a server

Press a server's name. Its apps light up, and those elsewhere that need one of them. **If it fails** says what becomes of each app: it starts again on another server, comes back from the newest backup, or finds no place. An app stands where it runs itself; if a part of it, such as its database, runs on this server, it stops too. While the first server is away nobody can open an app, because the sign-in and the console run on it.

## See how much goes where

Press **Data flow**. Each line is as thick as what the cell measured on it in the last 24 hours, only those lines run, and under the picture stand the busiest. Calls, tool calls, tokens and busy minutes of a database are compared only with their own kind. **Connections** shows the lines again without numbers.

## Good to know

- The numbers come from the wiring, `getWiring`, and who gets in and what leaves, `getBoundary`. Not measured: an app's own database, shared MariaDB and MySQL, and what an app sends to another without going through the cell's front door.
- A source that does not answer leaves its part out, and a line under the picture says which. **Try again** reads everything anew.
- For one app in detail, open it under Apps ([See what uses an app](https://get.eigen-platform.com/docs/guide/app-wiring.md)). For what each app is for, see [See what your apps do](https://get.eigen-platform.com/docs/guide/app-map.md).
