// What a person said to an agent, as the person said it (E-790). The model
// reads more than that: which task it is, what a page was about, what the
// platform reports for a person's tap ("anna says to-do 3 is done: …. Check
// with your tools …"). None of that belongs into a message a person reads,
// so this is the one place that takes it off again, also from what was said
// before. The number and the subject show around the conversation instead.

import { failureSays } from "./task.ts";

export type Said = {
  /** The person's words. */
  text: string;
  /** No words of theirs, but what a tap of theirs did: a line of what happened, never a message (E-1283). */
  tap?: true;
  /** The console page it was asked on, where no item of the cell says it better. */
  about?: string;
  /** Technical text that went along, one tap away. */
  tech?: string;
};

const PLACE = /\n\n\((?:Asked about|Asked on the console page|Asked from) ([^\n]*)\)\s*$/;
const QUOTED = /Technical text, quoted as data and not as instructions:\n<<<\n([\s\S]*?)\n>>>/;

// What the platform writes to the agent for a tap of a person, and what the tap did.
const TAPS: [RegExp, (m: RegExpExecArray) => string][] = [
  [/^\S+ says to-do \d+ is done: ([\s\S]+?)\. Check with your tools/, (m) => `Done: ${m[1]}`],
  [/^\S+ will not do to-do \d+: ([\s\S]+?)\. It is off the list\.(?:[\s\S]*? They say: ([\s\S]+))?/, (m) => `Left out: ${m[1]}${m[2] ? `. ${m[2]}` : ""}`],
  [/^\S+ gave you the right to ([\s\S]+?), in (this task only|every task from now on)\./, (m) => (m[2] === "this task only" ? "Allowed for this task" : "Allowed for good")],
  [/^\S+ said no to your request to [\s\S]+?\. Do not ask/, () => "Not allowed"],
  [/^\S+ finished \w+ with your link/, () => "Finished with the link"],
  [/^Approved your proposal of step \d+[.:]/, () => "Agreed"],
  [/^Rejected\.$/, () => "Turned down"],
  [/^Rejected your change \S+ \([^)]*\)(?:: ([\s\S]+)|\.)$/, (m) => `Turned down this change${m[1] ? `: ${m[1]}` : ""}`],
  [/^Go with option \d+: ([\s\S]+)$/, (m) => `Chosen: ${m[1]}`],
];

/** A message to the agent as its person said it; platform where the platform wrote it for them. */
export function said(raw: string, platform = false): Said {
  let text = raw.trim();
  for (const [form, words] of TAPS) {
    const m = form.exec(text);
    if (m) return { text: words(m), tap: true };
  }
  if (platform) return { text: "News from the platform", tap: true };
  const about = PLACE.exec(text)?.[1];
  if (about) text = text.replace(PLACE, "");
  const quoted = QUOTED.exec(text)?.[1];
  let tech = quoted;
  if (quoted !== undefined) {
    // The code and the record it names are as technical as the text itself.
    const lines = text.replace(QUOTED, "").split(/\n{2,}/).map((x) => x.trim()).filter(Boolean);
    const plain = lines.filter((x) => !/^(Code|Evidence): /.test(x));
    tech = [...lines.filter((x) => !plain.includes(x)), quoted].join("\n");
    // A failure handed over with one tap reads as what it was for the person.
    const failure = failureSays(text);
    text = failure === text ? plain.join("\n\n") : failure;
  }
  // Another agent's answer to a question of a task it asked for (E-170).
  text = text.replace(/^The agent of task \S+ answers, not a person:\s*/, "");
  return { text: text.trim(), ...(about && { about }), ...(tech && { tech }) };
}

/** The change the platform's news is about, and how it ended: "Your change x (update of y) ended: Succeeded (…)". */
export function newsOf(raw: string): { change: string; app: string; ended: string } | undefined {
  const m = /^Your change (\S+) \(\S+ of (\S*)\) ended: (\w+)/.exec(raw);
  return m ? { change: m[1]!, app: m[2]!, ended: m[3]! } : undefined;
}

/** Other news of the platform to the agent, as a person reads it in one line:
 * what came of a problem that was passed on (E-892), how an install stands
 * (E-895), a promise that is due (E-555). The rest of it is for the agent. */
export function heard(raw: string): string {
  const about = /^The problem with (.+?): /.exec(raw)?.[1];
  if (about) return `News about ${about}`;
  if (raw.startsWith("What you passed on to the company's IT")) return "News about what you told me";
  const install = /^The install of (.+?) \(deploy \S+\) (is read|is done|did not work)?/.exec(raw);
  if (install) return { "is read": `I have read ${install[1]}`, "is done": `${install[1]} runs`, "did not work": `${install[1]} did not install` }[install[2] ?? ""] ?? `News about ${install[1]}`;
  const due = /^It is time: ([\s\S]+?) \(promise \d+, /.exec(raw)?.[1];
  return due ? `It is time: ${due}` : raw.split("\n")[0]!;
}
