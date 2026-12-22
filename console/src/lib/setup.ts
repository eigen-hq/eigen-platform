// The first setup of a new cell (E-652) in words: what each step asks, why,
// and what happens without it. Pure, for the tests.
import type { components } from "./api/schema";
import type { IconName } from "../ds/icons";

export type Setup = components["schemas"]["Setup"];
export type Step = Setup["steps"][number];
export type StepId = Step["id"];

export type Words = {
  title: string;
  icon: IconName;
  question: string;
  why: string;
  /** What happens until it is done: said beside "Later" and on Start. */
  without: string;
  /** The way to leave it out for good; none where every company needs it. */
  skip?: string;
  /** What the cell has once it is done. */
  has: string;
  /** Where it is changed later. */
  page: string;
};
export const WORDS: Record<StepId, Words> = {
  company: {
    title: "Name", icon: "home", page: "/team",
    question: "What is your company called?",
    why: "Your apps carry this name, so people see at once that they are in the right place.",
    without: "Until then, each app shows its own name.",
    has: "Your apps carry your company's name.",
  },
  models: {
    title: "AI", icon: "ai", page: "/ai",
    question: "Which AI should help you?",
    why: "With it I answer your questions, find out why something broke and repair it. Backups, updates and sign-in run without it.",
    without: "Until then, I cannot answer questions or look into a problem.",
    skip: "We do without AI",
    has: "I can answer, look into problems and repair.",
  },
  backups: {
    title: "Backups", icon: "backup", page: "/backups",
    question: "Where should the copies of your data go?",
    why: "I copy your apps there every day. If this machine breaks, I bring them back from there. I recommend a storage bucket, because it is away from your machine.",
    without: "Until then, no app is backed up. I ask again tomorrow.",
    has: "Your apps are copied every day.",
  },
  mail: {
    title: "Mail", icon: "mail", page: "/mail",
    question: "Which mailbox should I send from?",
    why: "Invites, password resets and warnings go out as mail. Your own address is fine to begin with.",
    without: "Until then, you hand over each invite yourself, and no warning reaches you by mail.",
    skip: "We do without mail",
    has: "Invites and warnings go out by mail.",
  },
  apps: {
    title: "Apps", icon: "apps", page: "/catalog",
    question: "What does your company need first?",
    why: "Pick as many as you like. I set each one up, with one sign-in for all. You can add more at any time.",
    without: "Until then, there is nothing here to work with.",
    has: "Your first apps are here.",
  },
  people: {
    title: "People", icon: "team", page: "/team",
    question: "Who works here with you?",
    why: "Each person gets a link and signs in once for every app. Let one of them run the cell with you, so it never depends on you alone.",
    without: "Until then, the cell depends on you alone.",
    skip: "I work alone",
    has: "Your first people have their invites.",
  },
};

export const isStep = (id: string): id is StepId => Object.hasOwn(WORDS, id);

/** The step to ask next: the first open one after the given one, then from the start. */
export function nextStep(steps: Step[], after?: StepId): StepId | undefined {
  const i = steps.findIndex((s) => s.id === after);
  return [...steps.slice(i + 1), ...steps.slice(0, i + 1)].find((s) => s.state === "open" && s.id !== after)?.id ?? steps.find((s) => s.state === "open")?.id;
}

export const doneOf = (steps: Step[]) => steps.filter((s) => s.state === "done").length;

/** The day a step that was put off comes up again, as a person says it. */
export function againOn(until: string, now = Date.now()): string {
  const day = (t: number) => new Date(t).toDateString();
  const t = Date.parse(until);
  if (day(t) === day(now)) return "later today";
  if (day(t) === day(now + 864e5)) return "tomorrow";
  return `on ${new Date(t).toLocaleDateString("en", { weekday: "long", month: "long", day: "numeric" })}`;
}
