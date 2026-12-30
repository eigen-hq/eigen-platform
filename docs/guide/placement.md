> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Choose where an app runs

Keep an app in one place or on machines you trust, move it, or keep a second copy of its data.

The cell picks a machine with room for each app, and most apps need nothing more. Choose yourself when it matters where an app runs and where its data lies: data that must stay in one country or office, sensitive data that must never sit next to apps people only try out, or an app that should keep working if a machine dies.

Before you start: you need an admin role, and machines with their **Site** and **Trusted with sensitive data** set ([Add a machine](https://get.eigen-platform.com/docs/guide/machines.md)).

## Choose where it runs

1. Open the app's page, press the machine's name under **How it is built**, on a phone **Where it runs**: your sites as lanes, each machine as a tile, and, when a rule holds it there, why.
2. Press **Change** at the top of it.
3. Under **Runs in**, keep **Any site** or pick one of your sites. The app then runs and keeps its data only there.
4. If the app holds sensitive data, pick **Sensitive: trusted machines only** under **Its data**: it then runs only on trusted machines, never beside personal apps.
5. Read the line under it: whether the app stays or moves, and how much data is copied.
6. Press **Move it**.

Result: the move starts at once, also when an agent moves it, to a machine with room or because you asked; an app you gave a site stays there. The cell backs the app up, starts it on the right machine and copies its data there. The app is down about a minute; a large volume takes longer.

Tip: both together say, for example, "the HR app stays in Germany and on trusted machines": site `germany` and sensitive.

## Keep a second copy of its data

With two machines, the platform keeps a second copy of each company app's data on the other one by itself, as long as a quarter of that disk stays free. When an app needs the room, the copy makes way. If one machine dies, the app starts on the other without losing data. With one machine, the backups cover its loss.

To have one where the platform found no room, or to do without:

1. On the app's page, under **How it is built**, press **Files**, on a phone **Storage**.
2. Press **Keep a second copy**, then "Yes, keep a second copy".

Result: the state shows Copying, then On. The data takes twice the disk, and writes get a little slower. **Drop the second copy** frees it, and the platform makes none again until you ask.

## Good to know

- A personal app never runs on a trusted machine, so a sensitive app never shares a machine with the apps people try out.
- An app whose images exist for one processor type (x86_64 or arm64) runs only on machines of that type.
- Agents turn "move the wiki to the Frankfurt machine" into a change and say where it would go and how much data is copied. They move an app by themselves when that helps, never off a site you chose, and cannot set a machine's site or trust.

## If it does not work

- **Move it** is disabled, and the page says "No ready machine fits this": no ready machine matches the site, trust or processor type. Set a site or trust on a machine, add a machine, or change the choice.
- Setting a machine's site or trust is refused: an app running there could no longer stay under its own rules. Change where that app runs first.
- The move waits a long time: an admin or manager has not decided yet. Overview shows it as waiting.
- An app is stuck waiting after a move: no ready machine it may run on has room. The top of Machines says whether the room is enough, and which machine to add.
- A move is refused: it would leave the app nowhere to go, or no machine for two copies when it keeps a second copy. The reason shows.
- The second copy shows Waiting for a machine: fewer than two machines the app may run on, or the disk of the other one would be more than 75 percent full with it. Add a machine or free some of its disk, and the copy starts by itself.

## Details

- On **Where it runs** a filled tile is a machine the app runs on now, a dashed, faded tile one its rules rule out, a lock a trusted machine, and "its data" a machine that holds a copy of its data. A machine without a site stands under "No site named".
- "A copy of its data is still on machine-3, where it may no longer be: the cell moves it": data follows the app as far as it can, and the cell deletes that copy once a healthy one exists on an allowed machine.
- The cell copies data over the network between the machines, once. The cell prefers machines you joined over the server for apps. A copy of an app made from a backup keeps its original's rules and cannot change them.
- Before you set a site on an app, make sure a machine there is ready. Before you remove a machine, read its plan ([Remove a machine](https://get.eigen-platform.com/docs/guide/remove-machine.md)): it names the apps that must move.
- Second copy: only on cells whose storage can do it, and only for apps with data that are not personal. It shows Off, Copying (how many volumes are done), On or Waiting for a machine. With sites, it prefers a machine in another site, so an app survives the loss of a whole site. Placement rules apply to both copies. Dropping it is **Drop the second copy**, confirmed with Yes, and waits for approval too.
- Agents read sites, trust and room with `listNodes` and `capacity`, and propose a move with `updateApp` and its placement.
