// One way to hand something to the agent from anywhere (E-552): the search,
// a tile, a to-do. The dock in the corner opens with the words and, if
// given, what they are about.
let request = $state<{ text: string; about?: string; send: boolean; n: number } | null>(null);
let can = $state(false);
let n = 0;

export const ask = {
  get request() {
    return request;
  },
  /** Whether the person may hand the agent a task (admins, as the API says). */
  get can() {
    return can;
  },
  set can(v: boolean) {
    can = v;
  },
  /** Opens the dock with a draft; send sends it at once. */
  open(text = "", about?: string, send = false) {
    request = { text, about, send, n: ++n };
  },
  /** Closes a sheet, then opens the dock. The words are read before the sheet's item is gone. */
  after(close: () => void, ...args: [text?: string, about?: string, send?: boolean]) {
    close();
    this.open(...args);
  },
};
