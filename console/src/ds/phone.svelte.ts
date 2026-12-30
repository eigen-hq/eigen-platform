// On a phone (E-1613) a page is one answer and one step at a time: what else
// there is stands as lines, each a press away. The same width as the shell's.
import { MediaQuery } from "svelte/reactivity";

export const phone = new MediaQuery("(max-width: 720px)");
/** Where a page's picture has a column beside it (ds/page/Front.svelte). */
export const beside = new MediaQuery("(min-width: 1200px)");
/** The context of what stands in a sheet: there a part of a page is itself, not a line that opens it. */
export const INSIDE = Symbol("sheet");
