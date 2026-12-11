---
title: "Decide what staff ask for"
summary: "Staff ask for an app, for access to one, or to share their own. You say yes, no or ask back; a yes carries on to the running app."
area: Agents and changes
order: 3
icon: apps
page: /changes
---

Your colleagues ask for software where they work: in a tool of the company that offers it, or through their own AI assistant (Guide: Connect your own assistant). Each request comes to you as one question, on Overview and on top of Changes, `https://console.{{domain}}/changes`. People who ask for the same are one request.

Before you start: only admins decide requests.

## Say yes

1. Open Changes. Under **Waiting for a decision**, a request shows who asks, what for, and what a yes would do, such as "Install Vikunja?".
2. Press **See details**. Look at what does this already, what the app gets, whether the cell has the room, and **Who gets in**. Only those who asked get in unless they asked for more; tick what you want.
3. Press the first button: **Install it**, **Let them in**, **Share it** or **Set it up**.

Result: the platform installs or opens the app and lets them in. You are not asked again, unless the app turns out to want more than the request showed. They see each step where they asked, and the address once it is ready.

## Ask back, or say no

- **Ask back**: write your question. The request waits until they answer, and you can still decide it.
- **Decline**: write why. They read it as you wrote it.
- **Point them to it**: shows when they can open an app that does this already. It writes the question for you.

## Give them something else

Under **See details**:

- **Let them into this instead** opens an app that runs already to them.
- **What it would be** offers other apps of the catalog for the same job. Press one to see what it gets.
- **From outside the catalog**: paste a link to a Git repository or an image, and press **Take this**. The platform reads it after your yes. If it wants more than its own data and the internet, the install waits for you under Changes.

## See what became of a request

**Requests** on Changes lists what staff asked for, with the state of each. Open one for who asked, who decided and why, and the way to the app or the install.

## If it does not work

- "The last try did not work out": the install failed, and the request came back to you with the reason. Open the app from Apps, or ask Ops what is wrong, then decide again.
- "Nobody knows yet what would do this": they named something the catalog does not have. Press **Pick an app**, or ask back what they need it for.
- "request ... changed since you looked at it: look at it again": someone else joined, or the plan moved on. Read it again and decide.
- "There is no room": add a machine, or remove an app nobody needs (Guide: Add a machine).
- It stays **Being set up**: the install waits for something only you know, such as a key, or for your approval because it wants more. **See each step** on the request leads there.

## Details

- The plan is worked out by rule: from the catalog, the app's manifest and the free memory and disk. Only when no rule knows what somebody means does Ops look for it, for at most ten minutes; its words stand under **What Ops found**. Ops only looks things up for a request: what staff write cannot make it change anything.
- **Only** the people who asked get in through a group of the app's own, such as `vikunja-users`, under Organization. Add others there.
- When an earlier app of the same name left data, the request says so. The new app takes that data over.
- Staff ask with `findSoftware` and `createMyRequest` through their assistant: "I need something to plan our trade fair". They see what they can open already first. One person has at most five requests open at a time and sends at most 20 a day.
- A request of a person whose account is locked or gone closes by itself. What a yes set up stays.
- A closed request is deleted after a year.
- Who asked but is not among those you let in reads that the app runs but is not open to them, and that they can ask for access.
- Assistants never decide a request.
- For whoever builds a tool where staff ask: `docs/requests.md` in the platform's repository.
