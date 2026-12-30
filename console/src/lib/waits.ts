// What waits for a person, in one line: for a page that has the screen to
// itself, such as the first setup, where nothing else would tell them.
import type { components } from "./api/schema";

type S = components["schemas"];
export type Item = S["InboxItem"];

const ended = (s: string) => (/[.?!]$/.test(s) ? s : `${s}.`);
function lineOf(i: Item, first: (username: string) => string): string {
  switch (i.kind) {
    case "request":
      return ended(`${first(i.by.name)} asks for ${i.title.replace(/^Access to /, "access to ")}`);
    case "question":
      return ended(`An agent asks you: ${i.title}`);
    case "app":
      return ended(`${i.appTitle}: ${i.title}`);
    case "alert":
    case "attack":
    case "hold":
      return ended(`A warning: ${i.title}`);
    case "breach":
      return ended(`People's data may have got out. ${i.title}`);
    case "ai":
      return ended(i.title);
    default:
      return ended(`Something waits for your approval: ${i.title}`);
  }
}

/** The line and its button; undefined when nothing waits. first is what a person is called. */
export function waitLine(items: Item[], first: (username: string) => string): { says: string; yes: string } | undefined {
  if (!items[0]) return undefined;
  const one = lineOf(items[0], first);
  return items.length === 1 ? { says: one, yes: "View" } : { says: `${items.length} things wait for you. ${one}`, yes: "Look at them" };
}
