> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Sort people into groups

Sort people into groups, departments and teams, and decide through them who gets which apps.

A group is a list of people. Groups decide who may open which app, and a few of them give people a role in the cell ([Who may do what](https://get.eigen-platform.com/docs/guide/roles.md)). Make groups the way your company is organized, not one per person: a single person gets an app without a group ([Choose who can open an app](https://get.eigen-platform.com/docs/guide/access.md)). A group has one of three kinds:

- **Group**: a plain list. Everyone in it gets the apps open to it.
- **Department**: holds teams. Its own members and the members of all its teams get its apps.
- **Team**: belongs to one department. Its members get the team's apps and the department's apps.

Apps flow downwards only. Example: a department Sales with the teams Sales North and Sales South. An app open to Sales opens for everyone in either team. An app open only to Sales North opens for that team alone.

Before you start: you need an admin role. Groups are on Access, `https://console.cell.example.com/access`: **Who can use what** draws a door for each group, with its people in front of it and the apps it opens behind it. The door for everyone stands first.

## Make a group

1. Press **New group**.
2. Enter the **Name** as you say it in the company, such as Sales or Büro Süd. It shows like this everywhere.
3. Pick the kind: **Department**, **Team** or **Group**. For a team, also tap its department.
4. Press **Create the group**.

Result: the group has a door of its own. The door of a team stands under the one of its department.

## Put people in it

1. Press the group's name at its door.
2. Tap who belongs. Who is in stands above, who could join below, and a tap moves one person at once.

Result: it applies at once, without an approval, and the page says which app the person gains or loses. People get the group's apps the next time they sign in to the app. A person's own sheet on Team shows their groups too, and a tap there does the same.

## Rename a group

1. Open the group.
2. Change the name under **What people call it**, and press **Rename**.

Result: it is called so everywhere at once. Its people, its apps and every rule for it stay.

## Change a group's kind

1. Open the group.
2. Under **What it is**, pick the new kind, and for a team its department.
3. Press the button below, such as **Make it a** team.

A team moved to another department, or made a plain group, loses the old department's apps at its members' next sign-in. A team that becomes a department or a plain group keeps its members and its own apps.

## Remove a group

For a department that was dissolved, a team that is no more, or a group you made to try something.

1. Open the group, and press **Remove** at the bottom of its sheet.
2. Read what changes. The group stands on the left; the lines on its right say what hangs on it. **Stay in the company** is the people in it: their accounts, files and mail are not touched. Under it stands each app the group opened, and for a team each app of its department, with the people who can no longer open it (what someone gets through another group counts, so they are not named). A line with a gap in it is something that ends.
3. Press **Remove** with the group's name to go ahead, or **Not yet**.

Result: the group is gone and the page says what happened. Its place in each app is undone first, as a change that is approved with the removal, so no app is left naming a group that does not exist. An app the group was the last of opens to the admins only until you give it to people again; it never opens to everyone by accident. Apps that use another app's tools for the group stop doing so for it, and a rule that held only for the group goes, in people's own apps too.

A department with teams waits for them: the sheet lists the teams, and a tap opens each one. Remove the teams first, then the department; their people stay in the company. The groups of the platform itself, such as the admins, stay.

You cannot undo it: a new group of the same name starts empty and opens nothing. Remove people from a group, or take the group off an app, to change less.

## Good to know

- Ops does this for you too: ask it for the whole job, such as "set up Sales, Support and Finance as departments", and it does all of it, with one **Undo** ([Hand over a whole job](https://get.eigen-platform.com/docs/guide/whole-job.md)).
- Which groups may open an app is set on the app's page ([Choose who can open an app](https://get.eigen-platform.com/docs/guide/access.md)). Or do it on Access: press the app, then the door of each group that may open it, or the one for everyone. The bar below says who gets in and who no longer does; press **Give access**, **Take it away** or **Save**. Press a face there to see what that person opens. Under **Single people** stand those who were given an app without a group, and that app; **Choose people** leads to the app in your hand. Apart stand the apps that are still **Closed**, until their setup is done, and those with **No sign-in**. **Export as a list** downloads all of it as a table.
- For a department head who should decide on updates, restarts and restores of the department's apps: put them in the department group, not only a team of it, and give them the role Manager ([Who may do what](https://get.eigen-platform.com/docs/guide/roles.md)).
- You can also tap groups when you invite a person ([Add a person](https://get.eigen-platform.com/docs/guide/people.md)).

## If it does not work

- A person does not see an app after joining a group: they must sign in to it again. Check the app's groups on its page.
- "Create a department first" when you make a team: a team belongs to one.
- "still has teams": a department waits for its teams. Remove them first.
- Removing stops at an app, with its reason: the group is still there, and the apps before it are cleaned up. Fix the reason (an app that is paused is started first) and press **Remove** again.
- A team or department move is refused: a team belongs to one department, a department to none, and a department with teams stays one. Move or change its teams first.
- "There is a ... already", or "This name is taken": no two groups are called the same, whatever their kind. Pick another name.

## Details

- A group has a title, which people read, and a name underneath, which access, budgets, rules and the apps know: "Büro Süd" is `buero-sued`. The name is made from the first title and never changes, also when you rename the group. Through the API you give both (`createGroup`, `setGroupStructure` with `title`); a name has 2 to 63 characters: lowercase letters, digits, dot, underscore or hyphen. Names starting with `cell-` are the cell's own role groups: they cannot be made departments or teams, or given a kind.
- Two levels at most: a team belongs to exactly one department, a department to none, and a team holds no teams. A department does not get its teams' apps, and a team does not get another team's apps.
- A department's member list holds its direct members only; its teams keep their own. Apps a team gets through its department are marked with the department's name.
- Each tap sends only that one person, so two admins editing one group do not undo each other.
- Someone already inside an app keeps their session until it runs out. A person who leaves a group loses the tokens outside services hold for them ([Let people sign in to outside services](https://get.eigen-platform.com/docs/guide/sso.md)).
- With no group ticked, an app is open to everyone who works here. Apps without the cell's sign-in cannot be limited to groups.
- Auditors read groups. Agents change them at once when an admin asks and names the group and the people; removing one, and what they come up with themselves, waits for an admin's approval. Every change is in the audit log.
- Groups that make their members superusers of the identity itself are refused (403): those are managed in the identity, not here.
