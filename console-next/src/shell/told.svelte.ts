// What did not work, said over the page until it is read. As in Eigen Office,
// nothing is said of what went well: that is seen where it was asked for.
export type Told = { title: string; text?: string; bad?: boolean };

let all = $state.raw<(Told & { at: number })[]>([]);
export const told = {
  get all() {
    return all;
  },
};
/** The same again is the one that stands there already. */
export function tell(t: Told) {
  all = [...all.filter((x) => x.title !== t.title), { ...t, at: Date.now() }];
}
/** Something worked since: what went wrong before it has been put right. What came up just now may be about something else, and stays. */
export const settled = () => (all = all.filter((x) => !x.bad || Date.now() - x.at < 3000));
export const read = (t: Told) => (all = all.filter((x) => x !== t));
/** It is over, so nobody needs to read about it any more. */
export const over = (title: string) => (all = all.filter((x) => x.title !== title));
