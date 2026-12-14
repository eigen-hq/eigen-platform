---
title: "Sort people into groups"
summary: "Sort people into groups, departments and teams, and decide through them who gets which apps."
area: People and sign-in
order: 4
icon: building
page: /access
---

A group is a list of people. Groups decide who may open which app, and a few of them give people a role in the cell (Guide: Who may do what). Make groups the way your company is organized, not one per person. A group has one of three kinds:

- **Group**: a plain list. Everyone in it gets the apps open to it.
- **Department**: holds teams. Its own members and the members of all its teams get its apps.
- **Team**: belongs to one department. Its members get the team's apps and the department's apps.

Apps flow downwards only. Example: a department `sales` with the teams `sales-north` and `sales-south`. An app open to `sales` opens for everyone in either team. An app open only to `sales-north` opens for that team alone.

Before you start: you need an admin role. Groups are on Access, `https://console.{{domain}}/access`: each row of **Who can use what** is a group, each column an app.

## Make a group

1. Press **New group**.
2. Enter the **Name**, such as `sales`.
3. Pick the kind: **Department**, **Team** or **Group**. For a team, also pick its **Department**.
4. Press **Make the group**.

Result: the group is a new row. Departments come first, each followed by its teams, then the other groups.

## Put people in it

1. Click the group's name in its row.
2. Under People, tap who belongs. A tap adds or takes out at once.

Result: it applies at once, without an approval. People get the group's apps the next time they sign in to the app. A person's own sheet on Team shows their groups too, and a tap there does the same.

## Change a group's kind

1. Open the group.
2. Under Kind, pick the new kind, and for a team its department.
3. Press the button below, such as **Make it a** team.

A team moved to another department, or made a plain group, loses the old department's apps at its members' next sign-in. A team that becomes a department or a plain group keeps its members and its own apps.

## Good to know

- Ops does this for you too: ask it for the whole job, such as "set up Sales, Support and Finance as departments", and approve its plan once (Guide: Ask the agents).
- Which groups may open an app is set on the app's page (Guide: Choose who can open an app). On Access, the dots in a group's row show the apps it opens, its own, through its department, or because the app is open to everyone; the legend under the table tells them apart. Tap a dot to change who may open that app. **Export as a list** downloads the table.
- For a department head who should decide on updates, restarts and restores of the department's apps: put them in the department group, not only a team of it, and in `cell-managers`.
- You can also tap groups when you invite a person (Guide: Add a person).
- A group cannot be deleted or renamed today. To retire one, remove its members and take it off the apps.

## If it does not work

- A person does not see an app after joining a group: they must sign in to it again. Check the app's groups on its page.
- "No department yet" when you make a team: make the department first.
- A team or department move is refused: a team belongs to one department, a department to none, and a department with teams stays one. Move or change its teams first.
- "the name is reserved for the platform": the name starts with `cell-`. Pick another.
- "a group named ... exists": names are unique across all kinds. Pick another.

## Details

- A name has 2 to 63 characters: lowercase letters, digits, dot, underscore or hyphen. Names starting with `cell-` are the cell's own role groups: they cannot be made departments or teams, or given a kind.
- Two levels at most: a team belongs to exactly one department, a department to none, and a team holds no teams. A department does not get its teams' apps, and a team does not get another team's apps.
- A department's member list holds its direct members only; its teams keep their own. Apps a team gets through its department are marked with the department's name.
- Each tap sends only that one person, so two admins editing one group do not undo each other.
- Someone already inside an app keeps their session until it runs out. A person who leaves a group loses the tokens outside services hold for them (Guide: Let people sign in to outside services).
- With no group ticked, an app is open to everyone with an account. Apps without the cell's sign-in cannot be limited to groups.
- Auditors read groups. Agents change them only through a plan an admin approves, and never remove a group. Every change is in the audit log.
- Groups that make their members superusers of the identity itself are refused (403): those are managed in the identity, not here.
