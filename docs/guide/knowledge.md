> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Share knowledge with people and agents

Look around in what the company knows, see what belongs together, share how-tos, policies and links, and choose who reads what.

Knowledge is the cell's shared notebook: how-tos, policies, decisions, links to documents, and what your company writes in apps such as its wiki. The people you pick find what you share, and so do their own assistants (see [Connect your own assistant](https://get.eigen-platform.com/docs/guide/assistant.md)) and, within limits, the agents. Then "how do we restore a deleted file?" gets the company's answer, not a guess.

Everyone who works here can open Knowledge, `https://console.cell.example.com/knowledge`, also a person without a role.

## Look around

Knowledge opens as a living cloud, like a memory: every bright point is an entry, and what is near each other belongs together. The big tiles are the apps the entries come from, what people shared, and this guide. It turns slowly, light runs along its threads from entry to entry, and what your pointer passes wakes up.

1. Drag to turn it. Scroll or pinch to go closer: titles appear as you do. **Everything** shows all of it again; **Turn** stops its slow turning, or starts it again.
2. Press a tile in the space, or its name under **Where it comes from** below it, to see one app's part of it.
3. Press a point. The space flies there and lights up what belongs to it, and a note beside it names its links. Press **Open**, and the entry opens beside the space: its text, the way to its source, and its links with the reason for each.
4. Press a link, or a lit point, to go on from there. The way back is at the top of the entry, and your browser's back button does the same.

Below the space, **Where it comes from** and **Newest** say the same in words, for a phone, the keyboard or a screen reader.

## Find something

Type in the search box. A moment after your last key, the space flies to what matches and lights it up, and the matches are listed beside it under **Found**; Enter opens the first. You see your own entries, and those shared with everyone, with a group you are in or with you by name.

Ask in your own words and your own language. Search for a word or two, and first come the entries that have them; under **Means something similar** follow those that say the same in other words or another language: "umbrella" also finds "What to take along when it rains". A word is found inside a longer one and in another ending, too: "Pumpe" finds "Zahnradpumpen", "übergabe" finds "Schlüsselübergabe". Ask a whole question, such as "what to do on sick leave", and the entries that answer it best come first. The list is short: what is only loosely about it is left out, and if nothing fits, you see nothing. An order number or a name finds exactly that.

Above the entries stands what your apps have about it at this moment, under **In your apps right now**: the customer, their open invoice, a question they asked. Each app shows only what you may see there, and a press opens it in the app. An app that does not answer is named. Apps whose tools the platform cannot search are not asked.

Your own assistant finds both the same way, and so does an agent you ask.

What a colleague wrote in an app that is in Knowledge is found here too, with **Open in** as the way to it. You need not know which app it is in, nor have opened that app before.

## Say what belongs together

The cell links entries by itself: when one names the number, the address or the person of another, or when an app says so. You can add what it cannot know, and remove what is wrong.

1. Open an entry and press **Connect**.
2. Press the other entry's point in the space, or type its title and choose it.
3. To remove a link, press the cross beside it. **Undo** puts it back.

Under **May belong to this** an entry offers up to three others that are about the same and not linked yet. **Connect** beside one links the two; the cross says they do not belong together, and the offer does not come back.

Result: everyone who reads both entries sees the change. A link someone removed does not come back by itself.

## Choose who reads the texts for the search

To find by meaning, a small AI model has to read every entry once. The cell does this by itself: as soon as people or apps have shared something and a machine has plenty of memory free, it runs the model on that machine, and no text leaves the cell. If no machine has the memory to spare, an admin is asked once, under **Waiting for you** on the overview: a provider the cell already uses can read the texts, or nobody does. Nothing goes to a provider before an admin says so. An admin can look at the choice and change it any time.

1. In Knowledge, press the small line about the search under the search box, for example **Finds by meaning, too** or **Finds words only**.
2. Press **Who reads the texts** and choose:
   - **This cell**: a small model on your own machine. It takes about 290 MB of memory.
   - **A provider**: the text of every entry, and every search, goes to the provider named there. It takes no memory here. The platform finds a small, cheap model of that provider by itself and says what reading everything costs, usually less than a cent. **Name the model yourself** takes another one.
   - **Nobody, find words only**: entries are found only by the words in them. A question still finds those that have its most telling words.
3. Press the button below. It says what happens.

Result: the search keeps working while everything is read once, and the line shows how far it is. A few hundred entries take some minutes.

## Share something

1. Open Knowledge and press **Share something**.
2. Enter a **Title**.
3. Under **About**, choose the whole cell or one app. It decides which agents' tasks may read the entry.
4. Write the **Text**: steps, rules, a decision and why. **Load a text file** fills it from a `.md` or `.txt` file.
5. Or give a **Link** to where the rest lives. A text, a link or both; one is required.
6. Optional: set a **Review by** date. From then on the entry says that its review is due, as it may be out of date.
7. Under **Who reads it besides you**, tick **Everyone in the cell**, groups, or **People** by username, comma separated. With nothing ticked, only you read it.
8. Press **Share**.

Result: the entry opens beside its place in the space, linked with what it names, and its readers find it in the search.

Or ask an agent, or your own assistant: "Share with everyone: the printer on the first floor needs a restart on Mondays." Name who reads it: everyone, a group or a person. The entry is yours, as if you had written it here. "Remember that ..." alone makes a note the agents work with, not an entry.

## Bring an app into Knowledge

Most of what a company knows sits in its apps: files, tasks, notes, contacts, tickets. Once they are in Knowledge, people ask instead of searching: "what did we agree with Akkutec, and what is still open?"

Paperless and Documenso are in from the start: the cell knows what someone keeps private there and leaves it out. The setup asks once about Nextcloud, Kaneo, Penpot and Forgejo, when you choose them. An admin brings any other one in with one press.

1. In Knowledge, go to **Your apps** and press **Bring it in** beside the app. Or open the app under Apps and press **Knowledge** under **How it is set up**.
2. Read who finds it then. Whoever may open the app finds everything in it, also what someone keeps private in there, such as own notes or a board for two. Of some apps, such as Paperless and Documenso, the cell knows what is private: of those only what everyone in the app sees goes in, and the page says so. If that is too many people, press **Change who** first. While the app still waits for its setup, only admins find what is in it.
3. Press **Bring it into Knowledge**.

Result: the first entries are there after a few minutes, a big app takes longer. After that the cell looks every five minutes. It only reads: nothing in the app changes, and passwords and keys stay where they are.

To keep a part out, open the app's page again and press **In Knowledge**. Under **What is read** you see what the app is made of, such as Files, Calendar or Comments. **Exclude** beside one takes it out for everyone, **Bring in** brings it back. For a single folder, ask Ops: "Keep the folder HR of Nextcloud out of Knowledge".

To take the whole app out again, press **Keep it out of Knowledge**, then **Yes, keep it out**. Everything of it leaves Knowledge within a minute.

Or ask an agent, or your own assistant: "Bring Nextcloud into Knowledge."

## What apps bring

Some apps bring what people write in them by themselves, such as Eigen CRM and Eigen Service; there is nothing to set up. The first entries take a few minutes after the install, thousands of them up to an hour. Each person finds only what the app lets them read: close a page there, and it is gone from their search here at once.

An admin sees how it goes on the app's page: press **Knowledge** under **How it is set up** for how many entries, since when, and when it last looked.

1. To leave an app out, open it under Apps and press **Keep it out of Knowledge**, then **Yes, keep it out**. Its entries leave for everyone. In the app nothing changes.
2. To let it in again, press **Bring it into Knowledge**.

## Ask about an entry

Ops answers about running the cell. An admin finds the ask box at the end of a page of this guide and of what people shared. Ops reads the entry and what is linked with it, as far as you or an admin wrote it; for what others wrote, say in your question what matters.

An entry from an app, such as a ticket or a document, has no ask box: press **Open in** and work with it in its app, or ask your own assistant, which reads what you may read.

## What the agents read

- Agents read entries an admin wrote and shared with everyone or with the admins, about the whole cell or the app of their task.
- While an agent works for a person, it also reads what that person reads, if they or an admin wrote it, and what is in the apps you brought into Knowledge that this person may open.
- What an agent reads goes into its task, which every admin can read, and to the model provider (see [Choose the AI models](https://get.eigen-platform.com/docs/guide/models.md)). Put no passwords or keys in an entry.

## Good to know

- Only you change or delete your entry: **Change**, then **Save the change**; or **Delete**, then **Yes, delete for good**. Not even an admin reads an entry past its readers.
- The platform's guide is here too, for this release and with this cell's addresses. Press **Platform guide** under **Where it comes from** to see how its pages belong together.
- With the keyboard: the arrow keys turn the space, plus and minus go closer and back, Escape lets go of the point. The lists below the space open every entry. If your system asks for less motion, the space stands still and jumps instead of flying.
- An agent or your own assistant writes here only when you ask it to; the entry is then yours.

## If it does not work

- An entry you expected is not linked: the two do not name each other. Connect them.
- **Nothing shared with you matches**: the entry is one you may not read, or the search needs fewer or other words.
- The search says **Finds words only** and nobody chose that: no machine has plenty of memory free, or nobody has shared anything yet. Press it and choose who reads the texts. If it says that your providers have no model for this, add one that does (see [Choose the AI models](https://get.eigen-platform.com/docs/guide/models.md)).
- The search has a problem, or stays at "Getting ready": press the line; it says why, for example that no machine has the memory, that a provider refuses the model, or that the search spent its budget (see [Set budgets for AI](https://get.eigen-platform.com/docs/guide/budget.md)). Until it is solved, the search finds words.
- A page of an app is missing: new and changed ones arrive within five minutes or so. If the person cannot open it in the app, they do not find it here either. A long page is here with its first 20,000 bytes; words after that are found only in the app.
- Someone who just joined a group may find its pages here only after they signed in to the app again, since an app often learns of the group then. Someone who left one no longer finds them, at once.
- "In Knowledge" on the app's page says **Stopped**: it says why and what to do. **Restart** the app when it no longer lets Knowledge in; otherwise **Let Ops find out**. While the app does not answer, nobody finds its entries, as only the app knows who may read them.
- Something from an app you brought in is missing: the person may not open the app, its part is kept out, it is private in an app whose private things stay out, or it is not among the newest of a very big list. Your assistant and the agents look up the rest in the app itself. Scans and pictures without text are found by their name only.
- A colleague cannot see your entry: they are not among its readers. **Change** it and add their group or username.
- An agent does not know something you shared: it is not about the whole cell or the app of its task, not for everyone or the admins, or a non-admin wrote it. Ask an admin to share it for everyone in their name, or put it into a note (see [Read what the agents remember](https://get.eigen-platform.com/docs/guide/memory.md)).
- A task no longer writes notes or searches the web: it read an entry only its person reads, and became private. Ask for exactly that ("look it up on the web", "remember this"), or start a new task to do the rest without it.

## Details

- Search covers titles and text. A title ranks above the text, and capitals and accents make no difference (`ubergabe` finds `Übergabe`). An entry with the word itself, or a word that starts with it, comes first, then one that has it inside a longer word: a word of four letters only at its end (`akte` finds `Personalakte`, not `Charakter`), a shorter one only where a word starts. Without a model that reads the texts, an entry that has only some of the words is listed as the closest if none has them all, and for a question; the rarer a word is in your entries, the more it counts, and words such as "the" or "für" do not. With a model, next comes an entry that has a number you named, then what means something similar, the nearest first: three at most, and more only if they are about as near as the first. In a question of more than three words the nearest comes first even if another text has every word, unless a title has them all. Between two about as near, what your company wrote comes before this guide. A search for a number alone, or with quotes or a minus (`backup -photos`), looks for nothing similar.
- The cell's own model for this is `bekko-embedding-v1-a25m`, open (MIT), 137 MB to download once, more than 100 languages. It reads what is new or changed within about a minute. Over the API: `getKnowledgeSearch`, `setKnowledgeSearch`, and `getSimilarContext` for what may belong to an entry. Of a provider the platform takes the cheapest model that knows what German and English texts have in common; it tries them with sentences of its own, not with yours. OpenAI, Mistral, Google, Cohere and OpenRouter have such models, Anthropic has none.
- Search "guide assistant" or "guide restore" for a section of the guide. An open entry shows its text, link, what belongs to it, readers, who shared it and when, and its review date.
- A link shows only to who reads both entries. An entry you may not read shows neither as a link nor in a count.
- The cell links two entries when an app says so, when one holds the address of the other, names its number (such as `INV-2041`), names a person or a company that has an entry, or when both lead to the same page. Links follow each change and go with their entry. Your assistant and the agents get an entry's links with it, and connect or remove one when you ask.
- The space draws the newest 400 entries you may read; the search finds all of them, up to the newest 2,000. The same entries always land in the same places.
- Limits: **Title** up to 200 characters; **Text** up to 20,000 bytes, Markdown kept as it is; **Link** an `https://` or `http://` address up to 2048 bytes. A username that does not exist is refused. A group's readers include its teams, a department's those of its teams.
- A change names the version it started from, so two tabs cannot overwrite each other. The owner is the account, not the username: a later account of the same name owns and reads nothing of an earlier one. A removed person's entries stay readable for their readers, and nobody changes them.
- The guide comes with each update, and nobody changes it. Agents read it like any entry shared with everyone.
- An entry an ordinary person wrote and shared with everyone reaches agents only once an admin shares it in their own name. Another person's text never reaches an agent: an agent holds more rights than most people and would be steered past their rights.
- An agent reads as its person only while that account is active, and a task handed on to another agent keeps the same view.
- A private task writes no note, calls no outside tool, messages no outside agent, and neither searches nor reads the web (see [Let agents look things up on the web](https://get.eigen-platform.com/docs/guide/web-access.md)), unless the person it works for asks for exactly that. Only the person it works for replies to it or decides what it proposes.
- An assistant reads as its person, into the person's own client.
- What becomes private in Paperless or Documenso leaves the search within about five minutes, and an assistant that looks into the app does not find it from that moment on. Its notes and files go with it.
- An app whose manifest has `needs.context: true` pushes its own documents here (documents, tickets, people, companies), with the author and readers it knows. You read them like any entry but change them in the app. For BookStack, an app you can bring yourself, the cell has a connector that does it: it reads books, chapters and pages with an account of its own that can change nothing, not comments, attachments and pictures. An app's entries go within a minute after it is removed or kept out. Of those, agents read only what an admin or the person themselves wrote.
- Of an app you bring in, the cell reads the database (PostgreSQL, MariaDB, MySQL or SQLite), the files (text, Office, OpenDocument, PDF, calendars, contacts, mails) and the storage bucket, whatever app it is. The newest 3,000 of each list and 5,000 files of each volume are found in the search; `queryAppData` reaches all of them. It takes about 20 MB of memory for each app. A person's own app, a copy, and a database shared by several apps stay out. Over the API: `updateApp` with `{"knowledge": {"read": true}}`, `describeAppData`, `queryAppData`.
