---
title: "Groups, departments and teams"
summary: "Sort people into groups, departments and teams, and decide through them who gets which apps."
area: People and sign-in
icon: building
page: /organization
---

A group is a list of people. You use groups for two things: to say who may open an app, and to give someone a role in the cell (see Guide: Roles: who may do what). Make groups the way your company is organized, not one per person. Groups are in the console under Organization, `https://console.{{domain}}/organization`, section **Groups**. Only admins change groups; auditors read them. An agent or your own assistant cannot change groups.

## The three kinds

When you make a group you choose its **Kind**:

- **Group**: a plain list. Everyone in it gets the apps that are open to it.
- **Department**: holds teams. Its own members get its apps, and so do the members of all its teams.
- **Team**: belongs to one department. Its members get the team's apps and the department's apps.

So there are two levels at most: departments, and teams inside them. A team belongs to exactly one department, a department to none, and a team cannot hold teams. Apps flow downwards: a team gets its department's apps, a department does not get its teams' apps, and a team does not get the apps of another team.

Example: a department `sales` with the teams `sales-north` and `sales-south`. An app open to `sales` opens for everyone in either team. An app open only to `sales-north` opens for that team alone.

## Make a group

1. Under **Groups**, press **New group**.
2. Enter the **Name**: lowercase letters, digits, dot, underscore or hyphen, 2 to 63 characters. A name is unique across all kinds. Names starting with `cell-` are the cell's own role groups; do not use them for your own, and they cannot be made departments or teams.
3. Pick the **Kind**. For a team, pick its **Department** (make the department first; with none, the list says "No department yet").
4. Press **Add group**. Open the group to add people.

The list shows departments first, each followed by its teams, then the other groups. Each row shows the number of people, the first few faces and the apps the group gets; apps a team gets through its department are marked with the department's name. The first row, **Everyone**, shows the apps open to everyone with an account.

## Members

Click a group to open it. Under **Members**, tick who belongs, then press **Save members**. **Start over** drops your ticks. A department's list is its direct members only; its teams keep their own members.

- It applies at once, with no approval, and is in the audit log.
- Only the ticks you changed are sent, so two admins editing one group do not undo each other. If someone else changed the group meanwhile, the drawer says so; saving applies only your ticks.
- People get the apps of their new groups the next time they sign in to the app. Someone already inside an app keeps their session until it runs out. A person who leaves a group loses the tokens outside services (see Guide: How people sign in) hold for them, so that access ends too.
- You can also tick groups when you add a person (Guide: Add and manage people).

## Change a group's kind

In the group's drawer, under **Kind**, pick the new kind (and the department for a team) and press **Save kind**.

- A department that still has teams stays a department: the drawer says "Its teams ... belong to it. Move them first." Move or change the teams, then change the department.
- A team moved to another department, or turned into a plain group, loses the old department's apps at its members' next sign-in.
- A team that becomes a department, or a plain group, keeps its members and its own apps.
- Groups named `cell-...` cannot be given a kind.

There is no way to delete or rename a group today. To retire one, remove its members and take it off the apps.

## How groups give apps

Which groups may open an app is set on the app's page (Guide: Who can open an app and how people sign in). With no group ticked an app is open to everyone with an account. With groups ticked, a person opens it when they are in one of those groups, in a team of such a department, or, for a team, in its department. Apps without the cell's sign-in cannot be limited to groups.

The rows here only show the result: an app's logo sits on every group that may open it.

## Who may decide for a department

A manager decides on updates, restarts and restores of apps open only to the departments they are in themselves (not only through a team), and those departments' teams. So put your department heads into their department group and into `cell-managers`. See Guide: Roles: who may do what.

## When something goes wrong

- "a team belongs to one department, a department to none, and a department with teams stays one": the move would break the two levels. Fix the teams first.
- "the name is reserved for the platform": the name starts with `cell-`.
- "a group named ... exists": names are unique; pick another.
- A person does not see an app after joining a group: they must sign in again; check the app's groups on its page.
- Groups that make their members superusers of the identity itself are refused (403): those are managed in the identity, not here.
