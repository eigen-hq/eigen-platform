// Apps as tiles or as rows: how they left it, on this device.
type View = "tiles" | "rows";
let picked = $state<View>(localStorage.getItem("apps-view") === "rows" ? "rows" : "tiles");

export const view = {
  get apps() {
    return picked;
  },
  set apps(v: View) {
    picked = v;
    localStorage.setItem("apps-view", v);
  },
};
