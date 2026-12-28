// A question that must be answered before something is done that cannot simply be
// taken back. It opens right where it was asked for, as in Eigen Office.
import type { Snippet } from "svelte";

export type Asked = {
  title: string;
  /** What it means for them. */
  text?: string;
  /** The answer that does it, by its name: "Remove", never "OK". */
  yes: string;
  /** Data goes for good, or people lose something. */
  bad?: boolean;
  /** What there is to choose or to type first. */
  fields?: Snippet;
  /** Whether that is complete; left out, it always is. */
  ready?: () => boolean;
  does: () => Promise<unknown>;
};

let now = $state.raw<(Asked & { at: HTMLElement }) | undefined>();
export const asked = {
  get now() {
    return now;
  },
};
export const ask = (at: HTMLElement, what: Asked) => void (now = { ...what, at });
export const answered = () => (now = undefined);
