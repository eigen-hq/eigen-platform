> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# See whether you are protected

One page answers whether the cell is protected: its layers of protection, what waits for a decision, the sign-ins of the month and who can change everything.

Security answers one question: are we protected? Open it at `https://console.cell.example.com/security`. Admins and auditors see it; auditors read everything and change nothing.

## Read the answer

The headline counts the layers of protection that are complete, such as "Four of seven layers of protection are complete", and names what is open. The picture under it draws them as shells around your house, the outermost first. A shell with a gap is not complete. Each layer comes from what the cell measures, never from a setting alone:

- **Two-factor sign-in**: how many people with an account type a code from their phone after the password, and who signs in with a password alone.
- **Attacks**: whether every protection is on, and what was caught in the last day ([How the cell protects itself](https://get.eigen-platform.com/docs/guide/protection.md)).
- **Running apps**: whether the sensor watches every machine, and whether an alert waits for you ([An app did something no app should](https://get.eigen-platform.com/docs/guide/sensor.md)).
- **Files and mail**: whether the scanner checks uploads and mail, and what it holds.
- **Packages**: whether a package known as malicious was found in an app.
- **Known vulnerabilities**: whether an app carries a serious known security hole that an update waiting for you would close ([Close known security vulnerabilities in your apps](https://get.eigen-platform.com/docs/guide/holes.md)).
- **Updates**: whether an app runs an older version than the catalog has ([Keep apps up to date](https://get.eigen-platform.com/docs/guide/updates.md)).

Press a layer to see what stands behind it: the people, addresses, alerts or apps, each leading to its page. A layer the cell could not read just now says so, and the headline then never claims you are protected.

## Decide what waits for you

**Waits for you** at the top holds what only a person decides:

- An app the sensor disconnected: press **Decide how it comes back**, or **What it did** to read the alert first.
- An alert Ops could not judge: press **Disconnect it**, then **Yes, disconnect it**, or **It's harmless**.
- An app that runs a package known as malicious: **Decide ›** opens the app.

Auditors see the same items without the buttons.

## Act on a layer

- Under **Two-factor sign-in**, when it is not required yet, **Ask everyone for it** requires it from the next sign-in on ([Set the sign-in rules](https://get.eigen-platform.com/docs/guide/sign-in-rules.md)).
- **Blocked** shows what was caught, as hills over the last 14 days (the detection keeps 30 days, so a young cell shows fewer), and why. Open who is blocked now and press **Give access** beside an address that should get in. The detection only counts what it does from then on.
- **Protections** draws each protection as a gate in a wall around your servers: what it stops stands in front of it, or walks through when it is open. One that should be closed is amber. An admin flips the switch in the gate and changes the numbers beside it ([How the cell protects itself](https://get.eigen-platform.com/docs/guide/protection.md)).

Between the cards the agent proposes what it can close by itself: closing a gate that stands open, asking everyone for the code from the phone, or locking an account nobody has used for a while. Press its button and it is done, with **Undo** beside it.

## Sign-ins and accounts

**Sign-ins** draws the last 30 days: the sign-ins to the console and the apps, and beside them the tries that failed. It says "Nothing unusual" unless far more tries failed today than on a usual day. Below it stand the apps people signed in to today. It counts sign-ins, not use: a person who stays signed in makes no new one.

**Accounts** shows who can change everything: the admins, and apart from them the scripts with full rights. Take those rights from a script that does not need them: whoever finds its key can do the same. Below stand the accounts nobody used for a while. Each opens the person on Team, where you lock an account nobody needs.

## Good to know

- The page reads the cell again every 30 seconds.
- The last line of the page names the last action that touched security; the link beside it opens the audit log ([Read the audit log](https://get.eigen-platform.com/docs/guide/audit.md)).
- Not shown yet: whether data and connections are encrypted. Known holes come from public lists: a hole nobody has reported yet is not in them.
