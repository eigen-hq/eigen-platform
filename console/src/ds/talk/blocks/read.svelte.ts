// What every block of an answer shares (E-560): it reads its thing with the
// person's own rights and acts through the same API calls as the area
// pages. A refusal hides the block, a thing that is gone says so, any
// other failure shows with a retry.
import { api, ApiError, must, signedIn } from "../../../lib/api/client";
import type { Block } from "../../../lib/answerblocks";
import type { Change } from "../../../lib/change";
import { roleOf, type User } from "../../../lib/team";

export type Props = {
  task: string;
  b: Block;
  onhide: () => void;
  /** Opens the step the evidence was read in. */
  onstep?: (n: number) => void;
  /** Starts the reply box with these words. */
  onabout?: (text: string) => void;
};

export const refused = (e: unknown) => e instanceof ApiError && e.problem.code === "forbidden";
export const missing = (e: unknown) => e instanceof ApiError && e.problem.code === "not-found";

/** A block's reading of its thing. */
export class Reading<T> {
  data = $state<T>();
  error = $state<unknown>();
  gone = $state(false);
  constructor(
    private load: () => Promise<T>,
    private onhide: () => void,
  ) {
    void this.run();
  }
  run = async () => {
    this.error = undefined;
    try {
      this.data = await this.load();
    } catch (e) {
      if (refused(e)) this.onhide();
      else if (missing(e)) this.gone = true;
      else this.error = e;
    }
  };
}

/** A block's buttons: each runs the call its page makes, says what changed and reads again. */
export class Act {
  busy = $state("");
  said = $state("");
  failed = $state<{ error: unknown; again: () => void } | null>(null);
  constructor(private after: () => Promise<void>) {}
  run = async (key: string, call: () => Promise<string>) => {
    this.busy = key;
    this.failed = null;
    this.said = "";
    try {
      this.said = await call();
      await this.after();
    } catch (e) {
      this.failed = { error: e, again: () => this.run(key, call) };
    } finally {
      this.busy = "";
    }
  };
}

/** A part a role may not read is absent, not a failure. */
export async function maybe<T>(p: Promise<T>): Promise<T | undefined> {
  try {
    return await p;
  } catch (e) {
    if (refused(e)) return undefined;
    throw e;
  }
}

/** A change the person asked for here is theirs to decide, as on the area pages; one they may not decide waits under Changes. */
export async function decided(c: Change): Promise<Change> {
  if (c.phase !== "WaitingForApproval" || c.approval.decision || !c.mayDecide) return c;
  return must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
}
export const waits = (c: Change) => c.phase === "WaitingForApproval";

/** What the person may do: buttons only for a role that can press them. */
export const role = () => signedIn()?.role ?? "none";
export const isAdmin = () => role() === "admin";

/** The role that makes a lock or a new password worth a second question: "an admin", "a manager", "an auditor"; "" for anyone else. */
export function weighty(u: User): string {
  const r = roleOf(u);
  return r && r.role !== "viewer" ? `${r.role === "manager" ? "a" : "an"} ${r.label.toLowerCase()}` : "";
}

/** The person looking: a block never locks or resets their own account. */
export const me = () => signedIn()?.username ?? "";
