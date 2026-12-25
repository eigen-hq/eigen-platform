# Build on the platform's requests

People of a company need software: an app, access to one, or their own app for everyone. They ask for it where they work, in a chat, an office suite, an intranet or with their AI assistant. The request itself lives in the platform, an admin decides it in the console, and a yes carries on to the running app. This page is for whoever builds the place where people ask (E-494 to E-496).

You build: a way to ask and a list of what became of it. You do not build: who may do what, joining people who ask for the same, the decision, the install, the mails.

Two ways in, the same operations in both:

- **An app of the cell** with its own sign-in (`auth.mode: oidc`) that calls the platform for whoever is signed in to it.
- **A person's own assistant** over MCP: the operations are tools there (`findSoftware`, `createMyRequest` and so on). Nothing to build.

Everything runs with the rights of the signed-in person alone. They need no role in the cell. Your app sees nobody's requests but theirs.

## In the manifest

```yaml
access:
  auth:
    mode: oidc
    redirectPaths: [/callback]
  platformApi: [findSoftware, createMyRequest, listMyRequests, getMyRequest, answerMyRequest, withdrawMyRequest]
  platformEvents:
    path: /hooks/platform
```

Name only the operations you call. An admin reads this list in plain words when they install your app. Your app gets the addresses and keys through its templates:

| Template | What it is |
|---|---|
| `{{ .auth.platformApi.url }}` | The platform's API |
| `{{ .auth.platformApi.audience }}`, `.scope` | What to ask for in the token exchange |
| `{{ .auth.tokenUrl }}`, `{{ .auth.clientId }}`, `{{ .auth.secretName }}` | Your app's client |
| `{{ .auth.platformEvents.secretName }}` | The secret whose key `secret` signs the events sent to you |

## The operations

| Operation | Call | What it does |
|---|---|---|
| `findSoftware` | `GET /v0/me/software?for=...` | What does the job the person names: what they can open, what runs but is closed to them, what the catalog has |
| `createMyRequest` | `POST /v0/me/requests` | Sends a request |
| `listMyRequests` | `GET /v0/me/requests?after=...` | Their requests, or only what changed since a cursor |
| `getMyRequest` | `GET /v0/me/requests/{id}` | One of them |
| `answerMyRequest` | `POST /v0/me/requests/{id}/messages` | Answers a question, or adds something |
| `withdrawMyRequest` | `POST /v0/me/requests/{id}/withdraw` | Takes it back |

`api/openapi.yaml` has every field. An error is `{"error": "..."}` with a sentence the person can read.

There are three kinds, and the list may grow: show a kind you do not know by its `title` and `says`.

| `kind` | What for | Needs |
|---|---|---|
| `app` | Something new | `what` in their words, or `catalog`, or `product` (a name or a link) |
| `access` | An app that runs but is closed to them | `app` |
| `share` | Their own app, for the company | `app`, and `for` groups or everyone |

Every kind takes `for` (`me`, `groups` with `groups`, `everyone`) and `until` (a day).

## The states

Show `says` as it is, and a button for each entry of `next`. Then you need no table of states of your own.

| `state` | Means | `next` |
|---|---|---|
| `sent` | Nobody looked at it yet | `add`, `withdraw` |
| `looking` | Someone, or the platform's agent, looks at it | `add`, `withdraw` |
| `question` | The admin asks something; the last entry of `messages` | `answer`, `withdraw` |
| `approved` | Yes; it goes on by itself | |
| `setup` | Being set up | |
| `ready` | `app.url` opens it | `open` |
| `declined` | No, with the reason in `why` | |
| `withdrawn` | Taken back, or the account is gone | |

`ready`, `declined` and `withdrawn` are final. When an install fails, the request goes back to `looking`: an admin looks at it again, and the person has nothing to do. A yes can still end in `declined`, from `setup`: the admin let in others who asked for the same, and `says` tells the person to ask for access.

A person has at most 5 open requests and sends at most 20 a day (429 says when to try again). Closed requests stay for a year.

## From sign-in to ready

A small working tool that does all of this is in [`test/apps/requests`](../test/apps/requests) (one Python file, no dependencies); the live test `TestRequests` walks through it.

**1. Act for the person.** Exchange their access token for one of the platform:

```
POST {{ .auth.tokenUrl }}
Authorization: Basic <client ID:client secret of your app>

grant_type=urn:ietf:params:oauth:grant-type:token-exchange
subject_token=<the person's access token>
subject_token_type=urn:ietf:params:oauth:token-type:access_token
audience={{ .auth.platformApi.audience }}
scope={{ .auth.platformApi.scope }}
```

Send the answer's `access_token` as `Authorization: Bearer` on every call below. It lasts a few minutes: exchange again when you need it, do not store it.

**2. Ask what there is.** Anna wants "something like Trello":

```
GET /v0/me/software?for=something like Trello
```

```json
{
  "items": [
    {"state": "closed", "name": "board", "title": "Board", "capabilities": [{"capability": "projects", "title": "Projects and tasks"}],
     "ask": {"kind": "access", "app": "board"}},
    {"state": "available", "name": "kaneo", "title": "Kaneo", "usedFor": "Projects", "description": "Plan projects on boards, in lists and on a timeline ...",
     "capabilities": [{"capability": "projects", "title": "Projects and tasks"}], "ask": {"kind": "app", "catalog": "kaneo"}}
  ],
  "audiences": [
    {"for": "me", "title": "Just me"},
    {"for": "groups", "groups": ["sales"], "title": "Sales"},
    {"for": "everyone", "title": "Everyone in the company"}
  ],
  "ask": {"kind": "app"}
}
```

Show them in this order. `usedFor` is what people call it, in the language the call asks for: say it first and `title`, the product, beside it. `open` comes with a `url`: they may need nothing else. `request` on an item says that they asked for it already.

**3. Send it.** Take `ask` of what she picks, or the answer's own `ask` for something else, and add her words and one of `audiences`:

```
POST /v0/me/requests
{"kind": "access", "app": "board", "what": "I plan our trade fair with Ben", "for": "groups", "groups": ["sales"], "until": "2027-01-31"}
```

```json
{
  "id": "request-x7k2p", "kind": "access", "title": "Access to Board", "state": "sent",
  "says": "Sent. Lena Vogt decides about it. With a yes the rest happens by itself, and you hear of it.",
  "deciders": ["Lena Vogt"], "next": ["add", "withdraw"],
  "what": "I plan our trade fair with Ben", "for": "groups", "groups": ["sales"], "until": "2027-01-31",
  "app": {"name": "board", "title": "Board"}, "messages": [], "others": 0,
  "createdAt": "2026-12-11T09:00:00Z", "changedAt": "2026-12-11T09:00:00.000001Z"
}
```

The `id` stays the same for good. `title` says what it is about as people call it, with the product beside it where they differ, such as `Projects (Kaneo)`; `app.title` says the same once there is an app. For something from the catalog, `catalog` names its entry: that finds the logo before the app is there.

**4. Hear of a change.** The platform posts to your `path` within seconds:

```
POST /hooks/platform
Content-Type: application/cloudevents+json
webhook-id: request-x7k2p-7pv0cmk8w3
webhook-timestamp: 1797066000
webhook-signature: v1,<HMAC-SHA256 in base64>

{"specversion": "1.0", "type": "internal.cell.request.changed", "source": "https://api.example.com",
 "id": "request-x7k2p-7pv0cmk8w3", "subject": "request-x7k2p", "time": "2026-12-11T09:12:00Z", "datacontenttype": "application/json",
 "data": {"request": "request-x7k2p", "person": "0b1e...", "username": "anna"}}
```

It is a [CloudEvent](https://cloudevents.io) sent as a [Standard Webhook](https://www.standardwebhooks.com): check it with a library of the latter, or as `genuine()` in the example does. `data.person` is the `sub` of the person's sign-in. The event says whose request changed and nothing else: mark it as news for that person, and read it with their token when they are there.

Answer 2xx once you kept it. Anything else, or no answer within 15 seconds, and it comes again after 5 seconds, a minute, 5 minutes, 30 minutes, then every 2 hours for 3 days. The same event may come twice (same `webhook-id`); several changes while you were away may come as one. You hear only of people who may open your app. Ignore a `type` you do not know.

**5. Show what changed.** `listMyRequests` lists in the order of the last change, and its `cursor` goes on from there:

```
GET /v0/me/requests?after=<the cursor of your last call for her>
```

Keep one cursor per person. It also brings back what you missed after longer than 3 days. `more` says that there is another page: call again with the new cursor.

**6. Answer, add, withdraw.** The admin asked back, so `state` is `question` and `says` is "Lena Vogt asks: Does Ben need it too?":

```
POST /v0/me/requests/request-x7k2p/messages
{"text": "Yes, both of us"}
```

**7. Ready.** The next event leads to `state` `ready`, "You can open Board now." and `app.url`.

People who may not open any app that takes these events hear by mail instead, at a question, a yes, a no and when it is ready.

## What the admin sees

Nothing of it is yours to build. The people who ask for the same are one question in the console: who asks and why, what there is already, what it would be, what it gets, whether the cell has the room, and who gets in. A yes installs or opens it. What people write is shown to the admin as their words; an agent that prepares the decision treats it as data and can change nothing.
