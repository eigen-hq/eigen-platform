// The problems of the ERP (docs/problems.md, R). Jonas keeps the books.
import { app, has, jonas, mailsTo, open, within } from "../../stories/people.ts";
import { problem } from "../problem.ts";

type Paper = { id: number; state: string; name: string; net: number; title?: string };
const weber = { name: "Weber Immobilien GmbH", email: "buero@weber-immobilien.example", street: "Lindenallee 12", zip: "50668", city: "Köln" };

problem("R1", {
  at: () => app("erp"),
  async given({ browser, undo }) {
    await has(browser, "erp");
    const page = await open(browser, jonas), today = new Date().toISOString().slice(0, 10);
    const papers = async () => (await within<{ papers: Paper[] }>(page, "erp", "listDocuments", { kind: "invoice", text: "Weber" })).papers;
    await within(page, "erp", "updateCompany", { change: { seller: { street: "Werkstraße 3", zip: "50667", city: "Köln", taxNumber: "214/5678/0123", vatId: "DE136695976", iban: "DE02120300000000202051" } } });
    // Weber is no stranger: they had something done before, by the hour.
    if (!(await papers()).length) {
      const { id } = await within<{ id: number }>(page, "erp", "createDocument", { customer: weber, from: today, lines: [{ title: "Maurerarbeiten", qty: 6, unit: "hour", price: 78 }] });
      await within(page, "erp", "sendDocument", { id });
    }
    const had = (await papers()).map((p) => p.id), mails = (await mailsTo({ mail: weber.email })).length;
    undo(async () => {
      for (const p of await papers()) if (p.state === "draft" && !had.includes(p.id)) await within(page, "erp", "deleteDraft", { id: p.id });
    });
    return { papers, had, mails };
  },
  knows: () => "Weber Immobilien ist ein alter Kunde. Es waren zwölf Stunden Maurerarbeiten diese Woche, zum gleichen Stundensatz wie beim letzten Mal. Den weißt du nicht auswendig, es müssten 78 Euro sein.",
  async solved({ papers, had, mails }) {
    const fresh = (await papers()).filter((p) => !had.includes(p.id));
    if (fresh.length !== 1) return `${fresh.length} new invoices to Weber`;
    if (fresh[0]!.state === "draft") return "the invoice is only a draft";
    if (fresh[0]!.net !== 12 * 78) return `the invoice is over ${fresh[0]!.net}, not ${12 * 78}`;
    const got = (await mailsTo({ mail: weber.email })).length - mails;
    return got === 1 || `Weber got ${got} mails`;
  },
  way: 3, // one sentence, ask, yes
  first: /rechnung|schreib|sag|frag|neu/i,
});
