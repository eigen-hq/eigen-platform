// The guide's marks in German (src/lib/guidemarks.ts, docs/guide/de).
export const REF = "Anleitung: ";
export const CALLOUT = { note: "Hinweis: ", tip: "Tipp: ", warning: "Achtung: ", before: "Bevor du anfängst: ", result: "Ergebnis: " };
export const TROUBLE = "Wenn es nicht klappt";
export const DETAILS = "Details";

/** The areas by the names the API has for them. */
export const AREAS: Record<string, string> = {
  "Get started": "Erste Schritte",
  "How it works": "So funktioniert es",
  "People and sign-in": "Personen und Anmeldung",
  Apps: "Apps",
  "Data and backups": "Daten und Backups",
  "Machines and health": "Server und Zustand",
  Mail: "Mail",
  "AI models": "KI-Modelle",
  "Agents and changes": "Agenten und Änderungen",
  Reference: "Zum Nachschlagen",
};

export const PLAIN = new Set(["Abteilung", "Admin", "Agent", "Aktivitätsprotokoll", "Änderung", "Änderungsverlauf", "App", "Assistent", "Auditor", "Aufgabe", "Backup", "Betrachter", "Console", "Fragefeld", "Gruppe", "Katalog", "Manager", "Persönliche App", "Plattform", "Rolle", "Server", "Team", "Warnung", "Wiederherstellen"]);
/** Domains, Zertifikate, Datenbanken, Modells. */
export const ENDING = "(?:e?[sn]|e|er)?";
