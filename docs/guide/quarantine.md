> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Keep malware out of files and mail

What the cell checks before your colleagues get a file or a mail, what is in quarantine, and how to release a false alarm.

The cell checks files and mail for malware before anyone gets them: what people put into an app that has its files checked, such as Nextcloud, and every mail that reaches or leaves the cell's mailboxes. You set nothing up. The scanner starts by itself with the first mailbox or the first such app.

**Malware protection** shows all of it on one page: four lenses for what is watched (files, mail, what apps bring along and what they do), and a shelf with a jar for each thing that was stopped, which comes first once there is one. Press a lens to see what is behind it, a jar to read its story. A jar without a lid still runs. A card on Apps leads there, and what was stopped lately also waits for you on the overview.

## A file or a mail was stopped

Nobody got it. A file was refused as it came in. In place of a mail from outside, the recipient got a notice with the sender and the subject. Someone of yours who sent malware read in their mail program that it was refused.

1. Open **Malware protection** and press the jar with the file. The picture shows where it came from and that nobody got it; below you read **What it is** and **Where it came from**.
2. Follow **What you can do**. If one of your colleagues uploaded or sent it and does not know the file, their computer may be infected: have it checked.
3. Press **Delete it for good**. If you are not sure, ask in the box below first; Ops knows which file you mean.

To delete every file that waits at once, press the line under the shelf that says how many there are. What you leave alone goes by itself after 30 days.

## It was a false alarm

1. Open the file, press **It is a false alarm** and read what a release does.
2. Press **Release it**. A held mail goes to its recipients at once. A file can be uploaded again, or press **Download the copy** and hand it on.

Exactly this content passes from then on, in every app and in mail; a file that differs in one letter is checked anew. Your name stays in the record. Changed your mind? **Stop it again** holds for every place the same file was found. Agents and assistants can neither release nor delete.

## There is no room for the scanner

The scanner needs 1.1 GB of memory for its signatures. When no machine has that much left and keeps a fifth of its memory free, it does not start. Voice input and reading aloud make way for it first ([Add a machine](https://get.eigen-platform.com/docs/guide/machines.md)). Files and mail then pass unchecked, and the page and the overview say so. Choose one:

- **Add a machine**, and the scanner starts by itself.
- **Start it anyway**. The apps have less room on a busy day.
- **Go without it**. The page still says that nothing is checked; **Turn it on** brings it back.

## If it does not work

- "The scanner does not answer": until it does, apps refuse new files and mail waits at its sender, who tries again by itself, so nothing gets in unchecked. The cell restarts the scanner by itself; the page says why it stopped. Press **Ask Ops why** if it stays so. If work cannot wait, press **Let files and mail through for now**, and turn it on again afterwards.
- "checked against old signatures": the cell could not fetch new ones for four days, so newer malware goes unnoticed. The page shows the error. Most often the cell cannot reach `database.clamav.net` on the internet.
- "The scanner is starting": the first start downloads the signatures, which takes a few minutes. Until then everything passes.
- A very large archive is refused although nothing was found in it: checking it takes longer than four minutes, and what is not checked to the end does not get in. Hand it in as several smaller archives.
- Nextcloud says "Virus ... is detected in the file. Upload cannot be completed.": the check works. The file is in quarantine.

## What it cannot see

- New malware nobody has written a signature for yet, and what is inside an archive or document with a password.
- What comes after the first 100 MB of a file, or after 200 MB of an unpacked archive. The same goes for an archive with more than 10,000 files, or with archives in archives more than sixteen deep.
- Files people give to an app that does not have them checked. Press **Files** on the page to see the apps that do.
- Files that were in an app before. Nextcloud checks its own little by little.

No find is no proof. It takes nothing away from a computer's own virus protection.

## Your own app

An app your company built has its uploads checked with one line in its manifest, `needs.malwareScan: true`, and reads the scanner's address from `CLAMAV_HOST` and `CLAMAV_PORT`. Before an install you turn it on at the deploy: **Malware check**. An app whose Compose file brings a ClamAV of its own uses the cell's instead, without your doing. The app has to ask the scanner about each file and refuse it on a find; the cell cannot do that for it.

## Details

- See it work without any risk, with **Try it yourself** on the page: put the test file of EICAR, made for trying out virus scanners, into Nextcloud or mail it to a mailbox. It is harmless. Your computer's own protection may stop you from downloading it.
- The scanner is ClamAV. Its signatures come from the ClamAV project several times a day. No file, name or fingerprint leaves the cell.
- The quarantine keeps copies of up to 50 MB each and 256 MB in all for 30 days; when it is full, the oldest go first. A find without a copy stays on the list for 90 days. A larger mail from outside with malware is refused, and its sender learns why.
- Agents and people's assistants read the state and the finds with `getQuarantine`, without the people, senders and folders. The decisions are `releaseFind`, `deleteFind` and `setMalwareScanner`, for an admin, in the console or through their assistant.
- Malicious packages inside an app are another matter: [Deal with a malicious package](https://get.eigen-platform.com/docs/guide/malware.md).
