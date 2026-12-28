// What did not work, said over the page until it is read. As in Eigen Office,
// nothing is said of what went well: that is seen where it was asked for.
export type Told = { title: string; text?: string; bad?: boolean };

let all = $state.raw<Told[]>([]);
export const told = {
  get all() {
    return all;
  },
};
/** The same again is the one that stands there already. */
export function tell(t: Told) {
  all = [...all.filter((x) => x.title !== t.title), t];
}
export const read = (t: Told) => (all = all.filter((x) => x !== t));
