// What several parts of the frame open: the search, from the bar on top and from "All".
let open = $state(false);
export const search = {
  get open() {
    return open;
  },
  set open(v: boolean) {
    open = v;
  },
};
