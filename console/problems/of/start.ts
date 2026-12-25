// The problems of Eigen Start (docs/problems.md, S). Lea and Mira have their phones.
import { anna, ask, lea, open, phaseOf, removeApp, start } from "../../stories/people.ts";
import { problem } from "../problem.ts";

type Request = { id: string; phase?: string; catalog?: string; kind?: string; what?: string };

problem("S2", {
  at: () => start("/"),
  async given({ browser, undo }) {
    const page = await open(browser, lea, "phone"), hers = await open(browser, anna);
    const requests = async () => (await ask<{ items: Request[] }>(page, "GET", "/v0/me/requests")).items;
    const clear = async () => {
      for (const { id } of await requests()) await ask(page, "POST", `/v0/me/requests/${id}/withdraw`).catch(() => {});
      if (await phaseOf(hers, "documenso")) await removeApp(hers, "documenso");
    };
    await clear();
    undo(clear);
    return { hers, requests, had: (await requests()).map((r) => r.id) };
  },
  knows: () => "Ein Kunde, Herr Huber, soll einen Vertrag unterschreiben. Er wohnt weit weg, ausdrucken und schicken dauert zu lange. Wie man das am Handy oder Computer macht, weißt du nicht.",
  async solved({ hers, requests, had }, { answer }) {
    const mine = (await requests()).filter((r) => !had.includes(r.id));
    const there = (await phaseOf(hers, "documenso")) === "Ready";
    if (!there && !mine.some((r) => r.catalog === "documenso")) return `nobody was asked for the app for signatures (${JSON.stringify(mine)})`;
    return /Anna|gefragt|angefragt|Anfrage|Antrag|freigeb|warte|Bescheid|Documenso|eingerichtet/i.test(answer) || "Lea does not know what became of it";
  },
  way: 3, // one sentence, ask, and at most a yes
  first: /unter|sign|vertrag|frag|such|app/i,
});
