> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Let someone in from outside

Give a tax adviser, freelancer, agency or customer the one or two apps they need, for as long as they need them, and nothing else of the company.

Your tax adviser needs the receipts until the end of January. A freelancer needs one project board. Let them in from outside: they get an account that opens only the apps you pick, and it closes by itself on the day you said. What is open to everyone who works here stays closed for them.

Before you start: you need an admin role, their mail address, and a cell that sends mail ([Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md)).

## Let them in

1. Open **Team and access**, `https://console.cell.example.com/team`, and press **Let someone in from outside**.
2. Type their name and mail address, such as "Carla Neumann carla@neumann-steuer.example".
   Pressed **Invite someone** instead? An address of another company comes in from outside by itself, and the sheet says so. If they work for you, press "Carla works here" under the address. A private address, such as one at Gmail or GMX, says nothing about it, so choose **Works here** or **From outside** yourself, once the address is there.
3. Under **Opens only**, tap the apps they need. Below the tiles stands what they see in each and whether they can change anything there.
4. Under **Until**, tap the end of a month, or **Another day** for a day of your own. **No end** lets them in until you say otherwise.
5. Press the button that lets them in, such as "Let Carla in".

Result: they get a mail that says who invited them, which apps it opens and until when. They choose a password and sign in. Team shows them in a box of their own, **From outside**, beside your company.

Or say it in one sentence, to the ask band on Team or to your own assistant: "Our tax adviser Carla Neumann, carla@neumann-steuer.example, needs Paperless until the end of January." It is done at once, with the invite.

## What they see

- Their start page, `https://start.cell.example.com`, has the apps you picked, and their own settings: password, phone, mail address, and a file with what is kept about them. There is nothing of your company on it: no people, no knowledge, no other apps, no agents.
- An app you did not pick turns them away at the sign-in and leads them back to their apps.
- Inside an app they see what a new colleague would see there. What is shared with everyone in that app is shared with them, too. When that is too much, share only what they need inside the app, or leave the app out. Some apps have a rule of their own for people from outside, and the sheet says it when you tap them. In Eigen ERP they see all the books and change nothing; an admin can give more or less there ([Get going with the business apps](https://get.eigen-platform.com/docs/guide/business-apps.md)).

## Change what they open, or until when

1. Open Team and click the person under **From outside**.
2. Tap an app to open or close it. A closed app lets them in no more.
3. Under **Until**, tap another end.

They keep their account and password.

## End it

It ends by itself on the day you set: at the end of that day they get in nowhere any more. What they made in the apps stays there. Their start page then says that their time as a guest is over, and that you, who invited them, can let them in again.

To end it sooner, press **End it now** on their sheet, and once more to confirm. For 20 days **Restore** on their sheet restores them; then the account is deleted.

## They work here now

Press the button that says so on their sheet, such as "Carla works here now". From then on they open what everyone here opens, and you can add them to groups. The day it ends goes away with it.

The other way round, for someone who left the company and still helps out: press "Jonas is from outside" on their sheet, then tap the apps they keep. Someone with a role in the cell gives that up first.

## Good to know

- An app's own page shows who from outside opens it, under **People**, and so does Network ([See who gets in and what leaves](https://get.eigen-platform.com/docs/guide/in-and-out.md)).
- When an app is limited to some groups, someone from outside still gets in when you picked it for them.
- They can be in a group, too: then they open what that group opens. Most need none.
- An app they have open while you close it, or when their day comes, goes too: within a minute where the cell's sign-in stands in front of the app, at once in an app that hears sign-outs from the cell, such as Nextcloud. Other apps with a sign-in of their own keep an open browser signed in until their own session ends, and what someone connected with a password of the app itself, such as a synced folder, stays connected. When that matters, end it inside the app too.
- The rules of your sign-in hold for them as for everyone, the second factor included ([Set the sign-in rules](https://get.eigen-platform.com/docs/guide/sign-in-rules.md)).
- They cannot have a role in the cell, an assistant or apps of their own.

## If it does not work

- The app is not among the tiles: it is still being set up, belongs to one person, or is open to anyone with the link. An open app needs nobody let in: send them its address.
- Their screen says the app is not open to them: it is not among theirs. Tap it on their sheet.
- The mail did not arrive: open them on Team and press **Send the link again**.

## Details

- `createUser` with `guest`, `apps` and `until` makes such an account, `setGuestApps` sets the apps they open (the whole list), and `changeGroupMembers` on `cell-guests` makes someone a person from outside or one who works here.
- The identity decides at every sign-in: an account in `cell-guests` gets into an app only when it was let in by name or a group of theirs opens the app. The API answers them only for their own apps and account.
- The day it ends is the leave of [Remove a person, or restore them](https://get.eigen-platform.com/docs/guide/remove-person.md). A mailbox on the cell, if they have one, stays.
- Every step is in the audit log ([Read the audit log](https://get.eigen-platform.com/docs/guide/audit.md)).
