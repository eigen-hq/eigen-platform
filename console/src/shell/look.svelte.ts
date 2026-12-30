// Whether the appearance dialog is open (E-552): the settings page opens
// it, the shell shows it over every page.
let open = $state(false);

/** What a look is called: the code knows it by its key. */
/** The kit's names for how lively it is, as words of the console. */
export const LEVEL = ["Calm", "Lively", "Vivid"];
export const LOOKS: Record<string, string> = { Eigen: "Eigen", Website: "Website", Quieter: "Quieter", Warm: "Warm", Cool: "Cool", Contrast: "Contrast", Monochrome: "Monochrome" };

export const look = {
  get open() {
    return open;
  },
  set open(v: boolean) {
    open = v;
  },
};
