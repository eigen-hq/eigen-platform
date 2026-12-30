> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Make the access for a move by hand

For companies whose rules allow neither the code nor the command: a registration at Microsoft or a key at Google, made by your IT.

You need this only when the easy way of [Bring your company over from Microsoft 365 or Google Workspace](https://get.eigen-platform.com/docs/guide/move-your-company.md) is not allowed in your company. It takes someone who manages Microsoft or Google there about ten minutes. The access can only read.

## At Microsoft

Sign in at entra.microsoft.com as a global administrator.

1. Under "App registrations", press "New registration". Name it "Move", choose "Accounts in this organizational directory only", leave the redirect address empty and press "Register".
2. On its "Overview", copy the "Application (client) ID" and the "Directory (tenant) ID".
3. Under "API permissions", press "Add a permission", then "Microsoft Graph" and "Application permissions". Tick these nine and press "Add permissions":
   - `User.Read.All`, `Domain.Read.All`, `GroupMember.Read.All`
   - `Mail.Read`, `MailboxSettings.Read`, `Calendars.Read`, `Contacts.Read`
   - `Files.Read.All`, `Sites.Read.All`
4. Press "Grant admin consent" and confirm.
5. Under "Certificates & secrets", press "New client secret", choose three months, and copy its "Value" at once: it is shown only now.
6. In the console, open `https://console.cell.example.com/move`, choose Microsoft 365, and open **Microsoft does not take the code?**, **Sign in with a link**, **That does not work either?** and **Enter a registration**. Enter the three values and press **Continue**.

## At Google

Sign in at console.cloud.google.com as a super administrator.

1. Make a new project, named "Move".
2. Under "APIs & Services", turn on these five: Admin SDK, Gmail, Google Calendar, People and Google Drive.
3. Under "IAM & Admin", "Service Accounts", press "Create service account", name it "move" and press "Done". It needs no roles.
4. Open it, then "Keys", "Add key", "Create new key", "JSON" and "Create". The key file downloads.
5. In the console, open `https://console.cell.example.com/move`, choose Google Workspace, press **I have a key file already**, choose the file, enter the address you manage Google with and press **Continue**.
6. The console now shows a page at Google where everything is filled in: press "Authorize" there.

Result: the cell looks at what you have there, and you go on in the console as with the easy way.

## When the move is over

The cell cannot delete a registration somebody else made. The page says so at the end and links to the place at Microsoft: delete "Move" there. At Google, delete the project.

## If it does not work

- Google says that keys are not allowed: a rule of your company forbids them ("Disable service account key creation"). Someone who manages Google Cloud can lift it for this one project.
- "One part of Google is still turned off for the key": one of the five is missing, or it was turned on only a minute ago. The cell tries again by itself.
- "The key does not work any more": the secret ran out or was copied from the wrong column. Make a new one and take its value, not its ID.
