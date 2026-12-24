// Follows one change until it ends (E-910): whoever set something sees when
// it is so, or why it is not, right where they set it.
import { open, type Change } from "./change.ts";

/** Reads the change every other second until it ended or waits for someone; undefined once `gone` says nobody looks anymore. A read that fails is tried again. */
export async function settle(read: () => Promise<Change>, gone: () => boolean, every = 2000): Promise<Change | undefined> {
  while (!gone()) {
    const c = await read().catch(() => undefined);
    if (c && (!open(c) || c.phase === "WaitingForApproval")) return c;
    await new Promise((r) => setTimeout(r, every));
  }
  return undefined;
}
