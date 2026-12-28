// What an app of one's own comes as, told from what a person pasted.
import type { App, Deploy } from "./say";

/** A repository's link as one copies it from the address bar, with or without its https. */
export const linkOf = (s: string) => s.trim().replace(/^(?=(github\.com|gitlab\.com|codeberg\.org|bitbucket\.org)\/)/i, "https://");
export const linkKind = (s: string): "git" | "image" | "name" => (/^(https?|ssh):\/\/|^[\w.-]+@[\w.-]+:[^/\s]+\//i.test(linkOf(s)) ? "git" : /[/:.@]/.test(s.trim()) ? "image" : "name");

/** A Compose file has services at its top; a manifest has none. */
export function fileKind(text: string): "manifest" | "compose" {
  text = text.replace(/^---(?=\s|$)/gm, "   ");
  const pad = /^([ \t]*)[^\s#-]/m.exec(text)?.[1];
  if (pad === undefined) return "manifest";
  if (!/^\s*\{/.test(text)) return new RegExp(`^${pad}["']?services["']?[ \\t]*:`, "m").test(text) ? "compose" : "manifest";
  try {
    return "services" in (JSON.parse(text) as object) ? "compose" : "manifest";
  } catch {
    return "manifest";
  }
}

/** What an app that runs was set up by last, and where its versions come from since. */
export function madeBy(deploys: Deploy[] = [], a: App): Deploy | undefined {
  let d = a.uid ? deploys.find((x) => (x.appUID || x.start?.appUID) === a.uid) : undefined;
  for (let next; d && (next = deploys.find((x) => x.start?.follows === d!.name)); ) d = next;
  // A repository it was to be taken from counts once that went through.
  if (d?.start?.switch === "Now" && d.stage !== "Ready" && !d.start.follows) return undefined;
  return d?.adapts?.off ? undefined : d;
}
