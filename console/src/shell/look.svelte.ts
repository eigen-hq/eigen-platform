// Whether the appearance dialog is open (E-552): the settings page opens
// it, the shell shows it over every page.
let open = $state(false);

export const look = {
  get open() {
    return open;
  },
  set open(v: boolean) {
    open = v;
  },
};
