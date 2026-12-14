// What the agents learned from the admins' decisions (E-556), once for
// Settings and the dock: an answer in one shows in the other, and the
// dock stops saying it noticed something.
import { api, must } from "../../lib/api/client";
import type { components } from "../../lib/api/schema";

export type Offer = components["schemas"]["LearningOffer"];
export type Said = "yes" | "no" | "back";

let offers = $state<Offer[]>();
const said = $state<Record<string, Said>>({});
let loading: Promise<Offer[]> | undefined;
const key = (o: Offer) => `${o.agent}/${o.kind}`;

export const learning = {
  /** The offers as first read this session; answered ones stay, with what was said. */
  get offers() {
    return offers;
  },
  /** The offers nobody answered yet. */
  get waiting() {
    return (offers ?? []).filter((o) => !said[key(o)]);
  },
  said: (o: Offer): Said | undefined => said[key(o)],
  /** Reads them once per session; throws what failed, and a later call tries again. */
  load(): Promise<Offer[]> {
    loading ??= api
      .GET("/v0/learning")
      .then(must)
      .then((o) => (offers = o))
      .catch((e: unknown) => {
        loading = undefined;
        throw e;
      });
    return loading;
  },
  /** Sets the agent's askFirst for the offer's kind; throws what failed. */
  async decide(o: Offer, askFirst: boolean, then: Said): Promise<void> {
    must(await api.POST("/v0/learning", { body: { agent: o.agent, kind: o.kind, askFirst } }));
    said[key(o)] = then;
  },
};
