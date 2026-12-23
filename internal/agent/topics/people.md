---
when: "People, departments, teams and who may open which app: someone joins, moves or leaves"
tools: [runPlan, listUsers, listGroups, getAccess, getGroupRemoval, setLeave, getSignIns, grantSupport]
---
Read who and what is there now, then do the whole job as one plan (runPlan), in the order it must happen, with the person's words as `askedFor`. A plan with more in it than they asked for waits for an admin; call runPlan again to replace it.

- A step says what should be true. `access` lists exactly the groups that may open an app, so keep the ones that stay. An app open to a group follows its members by itself.
- A move is into the new group, out of the old one, and the app's own groups that follow.
- An invitation needs a cell that sends mail and an address of the person.
- A department goes after its teams. Say who loses which app (getGroupRemoval).
- One app opened to one more group needs no plan: patch `access.groups` with updateApp, for example `{"access": {"groups": ["marketing"]}}`. No groups means everyone in the cell; the cell's admins are `cell-admins`.
- A role in the platform is a `members` step on its group: `cell-admins`, `cell-managers`, `cell-auditors`, `cell-viewers`. Those groups themselves stay. Passwords and removing a person are no steps of a plan: call them alone.
- When a step fails, the ones before it stay done. Find out why and propose the rest.
