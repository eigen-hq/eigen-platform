// The extras (E-700): what the cell runs only where memory is left for it,
// in words a person without IT knowledge acts on.
import type { components } from "./api/schema";
import type { IconName } from "@cell/ui/icons";
import { gib, left, MALWARE } from "./malware.ts";
import { andList } from "./deploy.ts";

export type Extra = components["schemas"]["Extra"];

export const EXTRAS: Record<Extra["name"], { title: string; icon: IconName; does: string; without: string }> = {
  "malware-scan": { title: "Malware scan", icon: "shield", does: "Checks files and mail before anyone gets them.", without: "Files and mail pass unchecked." },
  "voice-input": { title: "Voice input", icon: "mic", does: "Writes down what you say to me.", without: "You type instead." },
  "read-aloud": { title: "Read aloud", icon: "chat", does: "Reads my answers to you.", without: "You read my answers instead." },
};

/** It would run and has no room; one a person insists on names the machine it does not fit on. */
export const waits = (x: Extra) => x.phase === "noRoom" || (x.mode === "on" && x.phase === "starting" && !!x.machine && (x.free ?? 0) < (x.need ?? 0));

/** The setting is ahead of what runs: the operator is at it. */
export const turning = (x: Extra) => (x.mode === "off" ? x.phase !== "off" && x.phase !== "idle" : x.phase === "off" || (x.mode === "on" && x.phase === "noRoom"));

/** A machine has the bytes, only not with a fifth to spare. */
export const squeezes = (x: Extra) => x.phase === "noRoom" && (x.free ?? 0) >= (x.need ?? 0);

/** How an extra is, in one line under its name. */
export function extraSaid(x: Extra): string {
  const w = EXTRAS[x.name];
  if (turning(x)) return x.mode === "off" ? "It stops within a minute." : "It starts within a minute or two.";
  if (waits(x)) return `Waits for memory: it needs ${gib(x.need)}, ${squeezes(x) ? `and with it less than a fifth would stay free` : `and the most free on one machine is ${left(x.free)}`}. ${w.without}`;
  switch (x.phase) {
    case "off":
      return x.chosen ? `Switched off. ${w.without}` : w.does;
    case "idle":
      return "Starts by itself with the first mailbox, or the first app that has its files checked.";
    case "starting":
      return `Is starting${x.why ? `: ${x.why}` : ""}.`;
    case "down":
      return `Does not answer${x.why ? `: ${x.why}` : ""}.`;
    default:
      return x.mode === "on" ? `${w.does} It stays on, also when memory gets tight.` : w.does;
  }
}

/** The extras in one statement. */
export function extrasHead(all: Extra[]): string {
  const w = all.filter(waits).map((x) => EXTRAS[x.name].title);
  if (w.length) return `${andList(w.map((t, i) => (i ? t.toLowerCase() : t)))} ${w.length === 1 ? "waits" : "wait"} for more memory`;
  const off = all.filter((x) => x.phase === "off").length;
  return off ? `${off === 1 ? "One is" : `${off} are`} off` : all.some((x) => x.phase === "starting" || x.phase === "down") ? "Not everything is up" : "There is room for all of it";
}

/** Voice input is off: an admin can switch it on right there. */
export const voiceOff = (all: Extra[]) => all.some((e) => e.name === "voice-input" && e.mode === "off");

/** Why one cannot speak now, before the microphone opens; "" when one can. */
export function voiceAway(all: Extra[], admin = false): string {
  const x = all.find((e) => e.name === "voice-input");
  if (!x || (x.phase === "on" && x.mode !== "off")) return "";
  if (x.mode === "off") return admin ? "Voice input is switched off. Once it is on, you speak and I write it down here." : "Voice input is switched off. An admin can switch it on under Machines. Type your question meanwhile.";
  if (waits(x)) return `Voice input waits for memory: it needs ${gib(x.need)}. It starts by itself once a machine has room. Type your question meanwhile.`;
  return "Voice input is starting. Try again in a few minutes, or type meanwhile.";
}

export const extraPath = (x: Extra) => (x.name === "malware-scan" ? MALWARE : "/machines");
