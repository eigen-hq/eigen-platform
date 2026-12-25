// What the console has to tell from the platform's own words, because the API
// gives no code for it. The API says them in this page's language (E-1134),
// so each stands here as every language has it; TestConsole holds them
// against the platform's words (internal/say/words_test.go).

export const SPOKEN = {
  /** An own app the sandbox cannot run (cell.CannotRun). */
  asCompanyApp: /run this one as a company app|als App der Firma laufen/,
  /** An app the cell cut off without a reason. */
  falseAlarm: /by a false alarm|durch einen Fehlalarm/,
  /** The backup target did not answer once, not that backups fail. */
  hourlyCheck: /^the hourly check|^die stündliche Prüfung/,
  /** A deploy waits for what only its person knows. */
  credentials: /credential|Zugangsdaten/i,
  /** A deploy stopped at a package known to be malicious. */
  malicious: /malicious package|schädliche[ns]? Paket/,
  /** Behind what one does to make room, before what comes of it. */
  unneeded: / while nobody needs it$|, solange niemand sie braucht$/,
  /** A private repository the cell cannot read. */
  mayNotRead: /may not read|darf das Repository nicht lesen/,
  /** Who was let in got a mail about it. */
  inviteWent: /^(an invite went|eine Einladung ging) /,
  /** Somebody is stopped by the app's groups, not by a rule. */
  notInGroups: /none of the app's groups|keiner der Gruppen der App/,
  /** No rule that lets people in fits. */
  noRuleFits: /allow rule|keine der Regeln|keine davon passt/,
  /** In the audit log: done by a person's assistant. */
  viaAssistant: /^(via assistant|über den Assistenten)/,
};
