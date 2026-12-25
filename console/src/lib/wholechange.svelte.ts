// The change a page is open on, whole (E-585): the change log lists an ended
// change without its manifest and what it printed, and one that is long over
// not at all (E-1057), so it is read by its name; until it is there, and if
// that fails, the log's shows.
import { api } from "./api/client";
import { open, type Change } from "./change";

/** listed is the log's change of that name, once it has read the log: null when the log has none. */
export function wholeChange(name: () => string | undefined, listed: () => Change | null | undefined) {
  let got = $state.raw<Change>();
  let none = $state("");
  $effect(() => {
    const n = name(), c = listed();
    // An open one is whole in the log, an ended one no longer moves.
    if (!n || c === undefined || (c && open(c)) || got?.name === n) return;
    // A failure is tried again with the page's next load.
    api.GET("/v0/changes/{name}", { params: { path: { name: n } } }).then((r) => {
      if (name() !== n) return;
      if (r.data) got = r.data;
      else if (r.response.status === 404) none = n;
    }, () => {});
  });
  return {
    get change() {
      const c = listed();
      return (!c || !open(c)) && got && got.name === name() ? got : (c ?? undefined);
    },
    /** There is no change of that name. */
    get none() {
      return !!none && none === name();
    },
  };
}
