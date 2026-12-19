// The change a page is open on, whole (E-585): the change log lists an ended
// change without its manifest and what it printed, so it is read by its
// name; until it is there, and if that fails, the log's shows.
import { api } from "./api/client";
import { open, type Change } from "./change";

export function wholeChange(listed: () => Change | undefined) {
  let got = $state.raw<Change>();
  $effect(() => {
    const c = listed();
    // An open one is whole in the log, an ended one no longer moves.
    if (!c || open(c) || got?.name === c.name) return;
    // A failure is tried again with the page's next load.
    api.GET("/v0/changes/{name}", { params: { path: { name: c.name } } }).then((r) => r.data && listed()?.name === c.name && (got = r.data), () => {});
  });
  return {
    get change() {
      const c = listed();
      return c && !open(c) && got?.name === c.name ? got : c;
    },
  };
}
