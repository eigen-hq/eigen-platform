> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Decide what staff ask for

Staff ask for an app, for access to one, or to share their own. You say yes, no or ask back; a yes carries on to the running app.

Your colleagues ask for software where they work: in a tool of the company that offers it, or through their own AI assistant ([Connect your own assistant](https://get.eigen-platform.com/docs/guide/assistant.md)). Each request comes to you as one question, on Overview, on top of Changes, `https://console.cell.example.com/changes`, and on top of Team. People who ask for the same are one request.

Before you start: only admins decide requests.

## Say yes

1. Open Team. Under **Waits for you**, a request shows who asks, the app they want and their words. The app stands there as people call it, with the product beside it, such as Passwords (Vaultwarden). The yes there lets in whom they asked for.
2. For the whole picture press the faces and the app (on Changes: **Look**): what comes with the app, what they wrote, what does this already, how much of the free room it takes, and who gets in. Tap the ways in you want; the picture follows. Only those who asked get in unless they asked for more.
3. Press the yes: **Install it**, **Give access**, **Share it** or **Set it up**.

Result: the platform installs or opens the app and lets them in. You are not asked again, unless the app turns out to want more than the request showed. They see each step where they asked, and the address once it is ready.

## Ask back, or say no

- **Ask back**, beside a person's words in the request: write your question. The request waits until they answer, and you can still decide it.
- **No**: write why and press **Decline**. They read it as you wrote it, with the way to ask again.
- **Point them to it**: shows when they can open an app that does this already. It writes the question for you.

## Give them something else

In the request:

- **Open this instead** opens an app that runs already to them.
- Beside the app it would be stand other apps of the catalog for the same job. Press one to see what comes with it.
- From outside the catalog: press **Something else**, paste a link to a Git repository or an image, and press **Take this**. The request then says which repository or image it is, and which version: its name is only what your colleague typed. The platform reads it after your yes. If it wants more than its own data and the internet, the install waits for you under Changes.

## See what became of a request

**Requests** on Changes and **Asked by colleagues** on Team list what staff asked for, with the state of each. Open one for its way from asked to ready, who decided and why, and the way to the app or the install.

## If it does not work

- "The last try did not work out": the install failed, and the request came back to you with the reason. Open the app from Apps, or ask Ops what is wrong, then decide again.
- "Pick what does it": they named something the catalog does not have. Press one of the apps shown, paste where it comes from, or ask back what they need it for.
- "request ... changed since you looked at it: look at it again": someone else joined, or the plan moved on. Read it again and decide.
- "There is no room": add a machine, or remove an app nobody needs ([Add a machine](https://get.eigen-platform.com/docs/guide/machines.md)).
- It stays **Being set up**: the install waits for something only you know, such as a key, or for your approval because it wants more. **How it was set up** on the request leads there, each step with its checks.

## Details

- The plan is worked out by rule: from the catalog, the app's manifest and the free memory and disk. Only when no rule knows what somebody means does Ops look for it, for at most ten minutes; its words stand under **What Ops found**. Ops only looks things up for a request: what staff write cannot make it change anything.
- **Only** the people who asked get in one by one: the app's page names them under **People**. Let others in there with **Change access** ([Choose who can open an app](https://get.eigen-platform.com/docs/guide/access.md)).
- When an earlier app of the same name left data, the request says so. The new app takes that data over.
- Staff ask with `findSoftware` and `createMyRequest` through their assistant: "I need something to plan our trade fair". They see what they can open already first. One person has at most five requests open at a time and sends at most 20 a day.
- A request of a person whose account is locked or gone closes by itself. What a yes set up stays.
- A closed request is deleted after a year.
- Who asked but is not among those you let in reads that the app runs but is not open to them, and that they can ask for access.
- Your assistant decides a request for you when you tell it to. An agent does so only on your words, never on what the person wrote who asks.
- For whoever builds a tool where staff ask: `docs/requests.md` in the platform's repository.
