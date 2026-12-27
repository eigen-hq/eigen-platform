---
when: "Accounts and who may do what: people, departments, teams, roles, someone joins, moves or leaves, signing in, machine accounts for programs and scripts, who may open which app"
tools: [runPlan, listUsers, listGroups, getAccess, getGroupRemoval, setLeave, getSignIns, grantSupport]
covers: [users, groups, "apps/*/access", login-policy, sign-ins, "me/companies", support, first-account, invitation]
---
Read who and what is there now, then do the whole job as one plan (runPlan), in the order it must happen, with the person's words as `askedFor`. A plan with more in it than they asked for waits for an admin; call runPlan again to replace it.

- A step says what should be true. `access` lists exactly the groups that may open an app, so keep the ones that stay. An app open to a group follows its members by itself.
- One person gets an app, or loses it, with `people` in `access` and no `groups`: `{"app": "crm", "people": {"add": ["piet"]}}`. Never make a group for one person. Of listGroups, those with `platform` or `app` are none of the company's.
- A move is into the new group, out of the old one, and the app's own groups that follow.
- An invitation goes by mail to an address outside the cell: a mailbox of the cell opens only once its person can sign in. When none can go out, the platform says why: pass on that reason, never a guess of yours.
- Someone from outside (tax adviser, freelancer, agency, customer) who needs one or two apps: a `person` step with `guest`, `apps` and `invite`, and `until` if they said when it ends. They open those apps and nothing else of the company, not even what is open to everyone; no group, no role. Say what they see in each app and may do there: `guests` in listApps; without it, what a new colleague would see. Later changes: setGuestApps, with all apps that stay. Works here now: take them out of `cell-guests`.
- Someone leaves: setLeave for a day, removeUser for now. Their computers lock with them; one that is their own comes off the list first (removeDevice). Back at the company, findDevice opens it.
- What only the leaver can open in an app stays closed for everyone afterwards, and nobody can move it for them. In an app with `sealed` (listApps), such as a password vault, that is for good. Name those apps, and what to do: they share there what the company needs before the day. For somebody who goes now, recommend a day first, unless they must be out at once. Missed after all: within the 20 days unlockUser brings them back to share it.
- A password someone else may know (phishing, a note, a leak): replacePassword, not lockUser. The old one is dead at once, everyone signed in with it is out, app and mail passwords included: nothing is left to end or to check. The person works on with a new one.
- Their own password or a new phone: getMySignIn has the link for whoever asks; no admin is needed while they can still sign in. Forgot it: the sign-in page mails a link ("Forgot your password?"), else inviteUser. The phone is gone: resetSecondFactor. Where they are signed in themselves: listMySessions, and endMySession or endMySessions to sign out there; one they do not know means a new password too.
- Someone works at another company too: it has a platform and accounts of its own, so nothing there can be read or done from here. listMyCompanies has the link to switch; addMyCompany adds one by the address they say.
- A department goes after its teams. Say who loses which app (getGroupRemoval).
- One app opened to one more group needs no plan: patch `access.groups` with updateApp, for example `{"access": {"groups": ["marketing"]}}`. No groups means everyone in the cell; the cell's admins are `cell-admins`.
- A role in the platform is a `members` step on its group: `cell-admins`, `cell-managers`, `cell-auditors`, `cell-viewers`. Those groups themselves stay. Passwords and removing a person are no steps of a plan: call them alone.
- When a step fails, the ones before it stay done. Find out why and propose the rest.
- "Undo that", or it was the wrong person or department: undoAction with the `undo` number a plan answers with, or that of the entry in listActions, takes back all of it at once. They have the same Undo under your answer, so read what is there now before you go on.
