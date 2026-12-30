> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Close known security vulnerabilities in your apps

See which apps carry known security vulnerabilities, how serious they are, and take the update that closes them.

Every app runs software other people wrote, and every week somebody finds a weakness in some of it. Every night the cell compares what each app brings along with a public list of known vulnerabilities (CVEs), and tells you when there is something to do. Most holes need nothing from you: they close with the app's next update.

## See where you stand

Open Security at `https://console.cell.example.com/security` and press **Known vulnerabilities**. Each app has one row: a light for each serious hole (critical or high), a big one for critical, lit where a newer package already fixes it. Beside the lights it says what removes them:

- "waits for your approval": the catalog has a newer version that may close them, and this app takes updates only when you say so. Only this turns the layer orange.
- "comes in the update window by itself": the app takes updates on its own. Nothing to do.
- "fix not shipped yet": somebody fixed the package, but no version of the app carries the fix yet.
- "no fix yet": nobody has published a fix.

Press an app: it shows the version that closes the serious holes, and **Update now** takes it right away. **Details** has the list: each hole with its package, the version the app runs and the one that fixes it. Press a hole's name to read about it. A link under the list adds the medium and low ones. On an app's own page, **Security vulnerabilities** under **Protection** opens the same list.

## Take the update

1. When an update waits, the agent has already looked into it: Start shows "Update <App> to <version>" with the reason. Say yes there, or press **Update now** at its holes.
2. The cell backs the app up first, updates it, and goes back by itself if the update fails ([Keep apps up to date](https://get.eigen-platform.com/docs/guide/updates.md)).

Result: the next night's scan shows which holes are gone. One that stays is still in the new version; it then reads "fix not shipped yet".

## Good to know

- A hole is a weakness someone could use, not proof that anyone did. Serious means critical or high, as the list rates it; medium and low ones are counted but never turn anything orange.
- Holes in the machine's own core (the kernel) are left out: an app's image carries such files but never runs them.
- The list is a copy in your cell, fetched every night at 03:00 in the cell's time zone, as long as you run an app. No name of the software you run leaves it.
- Packages made to steal are a different check, one that stops the app ([Deal with a malicious package](https://get.eigen-platform.com/docs/guide/malware.md)).

## If it does not work

- "Not scanned yet": the cell reads an app within minutes after it runs and compares it in the next round, a few minutes later. For your first app the cell first fetches the list, which takes a few minutes more.
- "Could not be scanned" or "1 image not scanned": the scanner could not read that software, and the reason stands beside it with what happens next. A scan asks for the memory it needs and runs only where that much is free: one that waited 15 minutes for a machine with room tries again a day later, sooner once a machine has more memory. A scan that runs short is read again at once with twice as much, up to 2 GiB; software that needs more than that is read again only when the app runs a new version. Nothing else on the machine is affected by either. Other failures are tried again a day later.
- The cell warns that its list of known vulnerabilities is out of date: it could not fetch a new copy for three days. Check that the cell reaches the internet; it tries again every hour.

## Details

- The scanner is Trivy. When the cell reads an app's image for the malware check, it also writes down every package in it (a software bill of materials). A job compares those lists with Trivy's database after every new copy, one app after the other at low priority.
- Apps you built yourself get the counts but no recommendation. Deploy them again to take newer packages.
- Scripts and assistants ask `getVulnerabilities`: the apps with what each has to do, or with `app` one app's holes, from the severity `min` (`high` by default). `getApp` carries the counts.
