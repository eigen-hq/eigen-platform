> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Bring your company over from Microsoft 365 or Google Workspace

Everyone, with their mail, calendars, contacts and files. The cell copies while people go on working, and you say when they switch.

Your people come over with their accounts, and with them their mail, calendars, contacts and files, shared mailboxes, mailing lists and the files of teams. The cell only reads at the old place and changes nothing there. Nobody notices anything until you say so, and if you change your mind, everything is as it was.

Before you start: be an administrator at the old place (a global administrator at Microsoft, a super administrator at Google), and be able to change the entries of your domain. Mail comes along when the cell has its own mail server ([Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md)), files when there is an app for them, such as Nextcloud.

## Let the cell in

1. On Start, press **Move here from Microsoft or Google**. It stands there in the first months and as long as your mail is still at one of them. `https://console.cell.example.com/move` leads there at any time. Choose where you are today.
2. At Microsoft, press **Copy it and open Microsoft**, paste the code and sign in. At Google, press **Copy the command and open Google**, paste it into the black window with Enter, and then press "Authorize" on the page the cell shows you.

The cell then looks who works there and what they have. That takes a minute or two.

## Copy

1. Look through the list. The cell suggests everyone who still works there; turn off whoever should stay.
2. Press **Start copying**. Everyone goes on working as before. How long it takes depends on how much there is: hours for a few people, days for a large company. The page first says what it gets ready, then whose mail and files are on the way, and about how long is left once enough of it is here to tell. What is new there keeps coming over. If the files have to wait for the app that keeps them, the page says so, and the number counts only what is really here. With no such app at all they stay at the old place: set up the one the page recommends, now or after the switch, and they follow by themselves.
3. Before you switch, one entry has to be added to your domain, where your company pays for it. It shows that the domain is yours and changes nothing else. There is no hurry: the page asks for it once everything is here. To have it done earlier, press **Get it ready now** at the end of the page. Then press **Show me the entry** to copy it there yourself, or **Somebody else does that for us** for a message you can send to whoever looks after the domain.

## Switch

1. When everything is here, the page says so. Pick a quiet moment, such as an evening or a Friday, and press **Switch now**, then **Yes, switch now**.
2. The cell brings over the last of it. Then everyone finds an invite in the mailbox they know: they choose a password and work here from then on.
3. Change the entries of your domain that the page shows now. Until they count, the cell keeps fetching new mail from the old place, so none is lost.

Result: your company works here. A week after new mail arrives here by itself, the cell takes its access at the old place away and the move is done. If files are still to come, it waits for them, for up to 60 days after the switch. Then look at your old contract. If something is still at the old place, the page names it and says how it gets here: bring it over first.

## What does not come along

Passwords, messages in Teams or Google Chat, forms and sites, bookable rooms, and links to single files that people shared with someone. The page names what of it concerns you before you start.

## If it does not work

- Microsoft does not take the code: open **Microsoft does not take the code?** and sign in with the link instead. If your company allows neither: [Make the access for a move by hand](https://get.eigen-platform.com/docs/guide/move-access-by-hand.md).
- "This account may not let the cell in": sign in with a global administrator.
- Someone's line says that something does not come over yet: the cell tries again every few minutes. Open the line to see what it is. You can also leave this person out and switch without them.
- All of it does not fit: press **Get more room**, or leave out who has the most.
- You want out: **Stop the move**. Nothing has changed at the old place. Who and what is here already stays here.

## Details

- Files land in a new folder in each person's files, named OneDrive or Google Drive; a team's files are shared with its people in one folder. Google's own documents come as Word, Excel and PowerPoint files.
- Whoever already has an account here keeps it, with their mailbox and password. Whoever shares a name with somebody else gets another one; their old address still reaches them.
- Appointments come without a mail to the guests. What people change or delete here during the copy stays that way.
- An assistant can do all of it with you: it reads the state with `getSwitchover`, begins with `startSwitchover`, picks who comes with `chooseSwitchover` and copies with `copySwitchover`. The switch itself (`switchOver`) always waits for your approval.
- At Microsoft the cell makes a registration of its own that may only read, and deletes it at the end. At Google it is a key that may only read; the cell deletes the key at the end, the empty project stays and costs nothing.
- The mail domain of the cell changes with the switch ([Use your own mail domain](https://get.eigen-platform.com/docs/guide/mail-domain.md)).
