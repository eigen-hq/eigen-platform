> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Limits that keep the cell safe

How often people, agents and assistants may do something, and what happens past a limit.

The cell counts how often each account does something, so a script gone wrong, a looping assistant or a flood from the internet cannot slow the cell down for everyone or send mail in your company's name. The limits sit far above what people and the cell's agents do in a working day; you meet one only when something runs away.

What counts, and how often it may happen:

- Every request of a person, an agent, an app or an assistant, by its account: 20 a second, 200 at once.
- Requests without an account, by the address they come from: 10 a second, 50 at once.
- Every request that reaches the cell from one internet address, whatever it asks for: 200 a second, 1000 at once. A whole office shares one address, so this stops only a flood.
- Mail to people (invitations, a test of a warning channel): 300 a day per account, all at once if needed, so you can invite the whole company in one go.
- Builds of apps: 60 an hour per account, 20 at once.
- Backups and restores started by hand: 30 an hour per account, 10 at once.
- Tasks for agents: 120 an hour per account, 30 at once. Asking how one stands does not count. What agents may spend is set by budgets.
- Voice input and read-aloud: 600 an hour per account.
- Calls to services outside the cell (their MCP tools, remote agents): 1200 an hour per account.
- Registrations of assistants: 30 an hour per internet address, 10 at once.
- Mail each sender sends out: 100 an hour and 500 a day. Past that the rest waits in the queue and goes later; nothing is lost.
- Model tokens each app spends a day with its own key: 10,000,000. Past that the app's AI features answer that the limit is reached until the next day.
- What each app sends out: 50 Mbit/s.

Past a limit, the cell refuses the request and says which limit it met and when to try again, for example "Too many builds. The cell takes at most 60 an hour. Try again in 2 min." A wait of a moment you never read about: the console and the cell's agents wait it out and go on by themselves. For a longer one the console shows that sentence where the action failed; nothing is lost, so try again after the wait. An assistant shows the same sentence and can try again.

If you meet a limit in normal work, tell the people who run your cell: the limit is too tight and should change, not your work.

Sign-in has its own protection: after several wrong passwords for an account, the sign-in for that account pauses for a while.

Apart from these limits, the cell bans addresses that attack it and can limit what one visitor does on a page of an app: [How the cell protects itself](https://get.eigen-platform.com/docs/guide/protection.md).
