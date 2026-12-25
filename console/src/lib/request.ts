// What staff ask for, in plain words for the admin who decides (E-496).
import type { components } from "./api/schema";
import type { IconName } from "./ui/icons";
import { groupNames } from "./groupname.ts";
import { personName } from "./who.ts";

export type Request = components["schemas"]["Request"];
type Plan = NonNullable<Request["plan"]>;
export type Source = components["schemas"]["RequestSource"];

/** "ana", "ana and ben", "ana and 2 others": the API's words for the same people. */
export function names(r: Request): string {
  const n = [...new Set(r.people.map((p) => personName(p.username)))];
  return n.length < 3 ? n.join(" and ") : `${n[0]} and ${n.length - 1} others`;
}

const many = (r: Request) => new Set(r.people.map((p) => p.username)).size > 1;

/** What they want, under their name. */
export function wants(r: Request): string {
  const s = many(r) ? "" : "s";
  if (r.kind === "access") return `ask${s} to get in`;
  if (r.kind === "share") return `offer${s} an app of their own`;
  return `ask${s} for an app`;
}

/** The one question of a request. */
export function question(r: Request, plan: Plan | undefined = r.plan): string {
  switch (plan?.way) {
    case "access":
      return `Open ${plan.title} to ${names(r)}?`;
    case "share":
      return `Make ${plan.title} a company app?`;
    case "catalog":
      return `Install ${plan.title}?`;
    case "source":
      return `Set up ${plan.title}?`;
  }
  return `What could do this: ${r.title}?`;
}

/** The yes, as a button says it. */
export const yes = (plan?: Plan) => ({ access: "Let them in", share: "Share it", catalog: "Install it", source: "Set it up" })[plan?.way ?? "source"];

/** Where something from outside the catalog comes from: its name is only what a colleague typed. */
export const from = (plan?: Plan) => (plan?.way === "source" ? plan.gets.find((g) => /^(source|image|chart)\//.test(g.id))?.says : undefined);

/** Whom a person asks for. */
export const forWhom = (p: { for: string; groups?: string[] }) => (p.for === "everyone" ? "for everyone" : p.for === "groups" ? `for ${groupNames(p.groups ?? []).join(", ")}` : "for themselves");

/** Where a request stands, for the list and the page. */
export function standing(r: Request): { label: string; tone: "neutral" | "agent" | "warn" | "ok" } {
  if (r.preparing) return { label: "Ops looks into it", tone: "agent" };
  const asks = r.people.find((p) => p.state === "question");
  switch (r.state) {
    case "question":
      return { label: `Waits for ${asks ? personName(asks.username) : "an answer"}`, tone: "neutral" };
    case "approved":
    case "setup":
      return { label: "Being set up", tone: "neutral" };
    case "ready":
      return { label: "Ready", tone: "ok" };
    case "declined":
      return { label: "Declined", tone: "neutral" };
    case "withdrawn":
      return { label: "Taken back", tone: "neutral" };
  }
  return { label: "Waits for you", tone: "warn" };
}

/** Whether it is still an admin's to decide: also while someone owes an answer. */
export const open = (r: Request) => ["sent", "looking", "question"].includes(r.state);

/** The way in a click on id leaves picked: everyone goes alone. */
export function pick(picked: string[], id: string): string[] {
  if (id === "everyone") return ["everyone"];
  const rest = picked.filter((x) => x !== "everyone");
  return rest.includes(id) ? rest.filter((x) => x !== id) : [...rest, id];
}

/** The source a pasted text names: a link is a Git repository, anything else an image. */
export function sourceOf(text: string): Source | undefined {
  const t = text.trim();
  if (!t || /\s/.test(t)) return undefined;
  return /^https?:\/\//i.test(t) ? { kind: "git", url: t.replace(/^http:/i, "https:") } : { kind: "image", url: t };
}

/** The project a product's link or name stands for, to find its logo. */
export const project = (product: string) => (/^https?:\/\//i.test(product) ? (product.replace(/[/?#]+$/, "").split("/").at(-1) ?? product) : product);

/** What finds the logo of what they ask for: the app, else its entry in the catalog, else the product they named. */
export const logoOf = (r: Request, plan: Plan | undefined = r.plan) => plan?.app ?? r.catalog ?? project(r.product ?? r.title);

/** What an admin weighs at a glance, before opening the rest. */
export function facts(r: Request, plan: Plan | undefined): { icon: IconName; text: string; warn?: boolean }[] {
  const out: ReturnType<typeof facts> = [];
  if (r.same.length) out.push({ icon: "apps", text: `${r.same.map((s) => s.title).join(", ")} ${r.same.length === 1 ? "does" : "do"} this already`, warn: true });
  if (plan?.reading) out.push({ icon: "search", text: "The platform still reads it" });
  else if (plan?.way === "source" && !plan.gets.length) out.push({ icon: "search", text: "The platform has not read it yet" });
  else if (plan && plan.way !== "access") {
    const wide = plan.gets.filter((g) => g.wide);
    out.push(wide.length ? { icon: "globe", text: `${wide[0]!.says}${wide.length > 1 ? `, and ${wide.length - 1} more` : ""}` } : { icon: "shield", text: "Keeps to itself" });
  }
  if (plan?.room) out.push({ icon: "disk", text: plan.room.fits ? "There is room" : "There is no room", warn: !plan.room.fits });
  const until = r.people.map((p) => p.until).filter(Boolean).sort()[0];
  if (until) out.push({ icon: "clock", text: `Needed by ${new Date(`${until}T12:00:00`).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" })}` });
  return out;
}
