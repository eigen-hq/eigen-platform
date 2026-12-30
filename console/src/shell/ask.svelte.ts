// One way to hand something to the agent from anywhere (E-552): the search,
// a tile, a to-do. The dock in the corner opens with the words and, if
// given, what they are about. The page it was asked on says which item of
// the cell that is (E-628).
import { api } from "../lib/api/client";
import { boundTo, type Bound } from "../lib/item";

let request = $state<{ text: string; about?: string; item?: Bound; send: boolean; hello?: string; /** Goes on with this one instead of a new one (E-790). */ task?: string; n: number } | null>(null);
let can = $state(false);
let brain = $state(true);
let duty = $state("");
let path = $state(location.pathname);
let here = $state("");
let hint = $state("");
let ways = $state.raw<string[]>([]);
let wanted = $state.raw<{ then?: () => void } | null>(null);
let n = 0;

export const ask = {
  get request() {
    return request;
  },
  /** Whether the person may ask here: everyone who works here (E-892), also before there is an AI: the question waits for one (E-1870). */
  get can() {
    return can;
  },
  set can(v: boolean) {
    can = v;
  },
  /** Whether the agents have a model to think with. Without one a question waits, and an admin connects one right there (E-1870). */
  get brain() {
    return brain;
  },
  set brain(v: boolean) {
    brain = v;
  },
  /** The admin whose own assistant does the agents' work while they have no model (E-893), "" for nobody's. */
  get duty() {
    return duty;
  },
  set duty(v: string) {
    duty = v;
  },
  /** Looks whether there is one by now. */
  async look() {
    const { data } = await api.GET("/v0/whoami").catch(() => ({ data: undefined }));
    if (data) [brain, duty] = [!!data.agentReady, data.onDuty ?? ""];
  },
  /** What waits for an AI to be connected over the page. */
  get wanted() {
    return wanted;
  },
  /** Connects an AI over the page an admin is on, then goes on with what needed it. */
  connect(then?: () => void) {
    wanted = { then };
  },
  leave() {
    wanted = null;
  },
  /** Does what an agent has a part in: with an AI at once, else after one is connected. */
  thinking(run: () => void) {
    if (brain || duty) run();
    else ask.connect(run);
  },
  /** The tasks an agent is at, or gets to by itself: without a model nobody starts one, and one that waits for the provider rests (E-1055), so no page says that it is being repaired. */
  atWork<T extends { phase: string; waits?: unknown }>(tasks: T[]): T[] {
    return tasks.filter((t) => (brain || duty ? !t.waits : t.phase === "Running"));
  },
  /** The page that is open, as the shell tells it. */
  get path() {
    return path;
  },
  set path(v: string) {
    path = v;
  },
  /** What the open page calls its item, as its own ask box says it. */
  get here() {
    return here;
  },
  set here(v: string) {
    here = v;
  },
  /** What the open page's own box would say and offer: on a phone the one line at the bottom says it. */
  get hint() {
    return hint;
  },
  get suggest() {
    return ways;
  },
  says(text: string, suggest: string[]) {
    hint = text;
    ways = suggest;
  },
  /** Opens the dock with a draft; send sends it at once. With an empty draft, hello says what it is about; it is shown, never sent. */
  open(text = "", about?: string, send = false, hello?: string) {
    request = { text, about, item: about ? boundTo(location.pathname, about, true) : undefined, send, hello, n: ++n };
  },
  /** Opens the dock on a conversation there is. */
  resume(task: string) {
    request = { text: "", send: false, task, n: ++n };
  },
  /** Closes a sheet, then opens the dock. The words and the address are read before the sheet's item is gone. */
  after(close: () => void, ...args: [text?: string, about?: string, send?: boolean]) {
    this.open(...args);
    close();
  },
};
