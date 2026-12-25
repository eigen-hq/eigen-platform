// What the console has to tell from the platform's own words, because the API
// gives no code for it. The API says them in this page's language (E-1134),
// so each stands here as every language has it; unit/spoken.test.ts holds
// them against the platform's words (internal/say).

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
};
