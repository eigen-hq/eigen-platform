// What the guide's text is marked with (docs/guide/README.md), in the
// language the console is in: the API answers the page in the same one
// (E-1620). German has its own in i18n/de/lib/guidemarks.ts.

/** Stands before another page's title: "Guide: Add a person". */
export const REF = "Guide: ";
/** What a paragraph starts with that is drawn as a callout. */
export const CALLOUT = { note: "Note: ", tip: "Tip: ", warning: "Warning: ", before: "Before you start: ", result: "Result: " };
/** The heading of what can go wrong, and that of what one can read but need not. */
export const TROUBLE = "If it does not work";
export const DETAILS = "Details";

/** The areas in words other than the API has for them: none in English. */
export const AREAS: Record<string, string> = {};

/** Words of the glossary that everyone knows: they stay plain. */
export const PLAIN = new Set(["Admin", "Agent", "App", "Ask box", "Assistant", "Audit log", "Auditor", "Backup", "Catalog", "Cell", "Change", "Change log", "Console", "Department", "Group", "Machine", "Manager", "Personal app", "Restore", "Role", "Task", "Team", "Viewer", "Warning"]);
/** How a word may end in a sentence. */
export const ENDING = "s?";
