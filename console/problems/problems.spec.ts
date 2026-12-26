// Lets a test person at one problem of docs/problems.md and says how well it
// was solved (make problems RUN=P5). The run makes the situation, writes what
// the person gets to read, waits for them, and looks at the cell afterwards.
import { chmodSync, copyFileSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { setTimeout as wait } from "node:timers/promises";
import { test } from "@playwright/test";
import { digits, fresh, isIn, mailsTo, open, setUp, stranger } from "../stories/people.ts";
import { german, silent } from "./given.ts";
import { hand } from "./hands.ts";
import { brief, persons, peter } from "./persons.ts";
import { count, level, problems, read } from "./problem.ts";
import { protocol } from "./protocol.ts";

// Secret ones lie outside the repo, with a document of their own.
const secret = process.env.PROBLEMS_SECRET;
const entries = read();
if (secret) for (const [id, p] of read(readFileSync(`${secret}/problems.md`, "utf8"))) entries.set(id, p);
for (const dir of [new URL("./of/", import.meta.url).pathname, ...(secret ? [`${secret}/`] : [])])
  for (const f of readdirSync(dir)) if (f.endsWith(".ts")) await import(dir + f);
for (const id of problems.keys()) if (!entries.has(id)) throw new Error(`docs/problems.md has no problem ${id}`);

const control = process.env.WORLD_CONTROL!;
const model = async (q = "", method = "GET") => (await (await fetch(`${control}/model/open${q}`, { method })).json()) as { id: number; asked: unknown }[];
// Where the stand-in for the AI has its program.
const standin = `${process.env.PROBLEMS_OUT ?? "/tmp/problems"}/standin`;

for (const [id, how] of problems) {
  const p = entries.get(id)!;
  test(`${id} ${p.says}`, async ({ browser }) => {
    const all = `${process.env.PROBLEMS_OUT ?? "/tmp/problems"}/${id}`;
    mkdirSync(all, { recursive: true });
    const run = Math.max(0, ...readdirSync(all).map(Number).filter(Boolean)) + 1, dir = `${all}/${run}`;
    mkdirSync(dir, { recursive: true });
    const undo: (() => Promise<unknown>)[] = [];
    setUp.run = `${id}-${run}`;
    try {
      // A run that was broken off may have left the stand-in switched on. The
      // situation needs the answers it says itself.
      mkdirSync(`${standin}/active`, { recursive: true });
      if (!readdirSync(`${standin}/active`).length) await model("?live=false", "POST");
      const role = persons[p.who]!;
      // First, since what the situation asks the agents belongs to it.
      if (role.is !== peter && isIn(role.is)) await silent(browser, role.is);
      const facts = await how.given({ browser, undo: (what) => undo.unshift(what) });
      if (role.is !== peter) await german(browser, role.is);
      const page = await (role.is === peter ? fresh : how.out ? stranger : open)(browser, { ...role.is, language: "de-DE" }, p.device);
      await how.arrive?.(page, facts);
      await page.goto(how.at());
      // From here on a stand-in answers for the AI in the product: one for all
      // runs that go on side by side.
      const begin = `${standin}/active/${id}-${run}`;
      writeFileSync(begin, "");
      await model(`?live=true&set=${setUp.run}`, "POST");
      undo.unshift(async () => {
        rmSync(begin);
        if (!readdirSync(`${standin}/active`).length) await model("?live=false", "POST");
      });
      copyFileSync(new URL("./standin.py", import.meta.url), `${standin}/standin.py`);
      writeFileSync(`${standin}/denk`, `#!/bin/sh\nWORLD_CONTROL=${control} exec python3 "$(dirname "$0")/standin.py" "$@"\n`);
      chmodSync(`${standin}/denk`, 0o755);
      // A question of somebody else's run holds nobody up here.
      const asked = new Set<number>(), others = Object.values(persons).filter((o) => o !== role).map((o) => o.is.name);
      const mine = async () => {
        const open = (await model()).filter((q) => ((said) => said.includes(role.is.name) || !others.some((o) => said.includes(o)))(JSON.stringify(q.asked)));
        for (const q of open) asked.add(q.id);
        return open.length;
      };
      let unanswered = false;
      const thinking = async () => {
        // The agent may ask the model again a moment after an answer.
        const until = Date.now() + 5 * 60_000;
        for (let quiet = 0; quiet < 3; await wait(500)) {
          quiet = (await mine()) ? 0 : quiet + 1;
          if (Date.now() < until) continue;
          unanswered = true;
          throw new Error("Der Test ist gestört, das liegt nicht an dir. Hör jetzt auf: ./tu aufgeben \"gestört\"");
        }
      };
      const from = Date.now();
      const end = await hand(
        { page, dir, home: how.at(), phone: p.device === "phone", mails: () => mailsTo(role.is), code: () => digits(role.is), files: how.files?.(facts) ?? {}, thinking },
        () => {
          writeFileSync(`${dir}/brief.md`, brief(p, role, dir, how.knows?.(facts) ?? "", how.out));
          console.log(`READY ${id} ${dir}/brief.md`);
        },
      );
      if (unanswered) throw new Error(`nobody answered the model for ${id} in 5 minutes: this run does not count`);
      const { steps, answer } = end;
      let state: true | string = "";
      for (const until = Date.now() + 30_000; state !== true && Date.now() < until; await wait(1000)) state = await how.solved(facts, end).catch((e: Error) => e.message.split("\n")[0]!);
      const solved = state === true, counted = count(steps, how.first, solved);
      const itself = solved && !!(await how.itself?.(facts));
      const result = { id, run, says: p.says, who: p.who, device: p.device, start: p.start, target: p.target, criterion: p.solved, way: how.way, solved: state, itself, ...counted, ...level(counted, solved, itself, how.way), answer, seconds: Math.round((Date.now() - from) / 1000), modelTurns: asked.size };
      writeFileSync(`${dir}/result.json`, JSON.stringify(result, null, 1));
      writeFileSync(`${dir}/index.html`, protocol(result, steps));
      console.log(`RESULT ${id} run ${run}: level ${result.level} of ${p.target}, ${result.because}. ${dir}/index.html`);
    } finally {
      await model(`?set=${setUp.run}`, "POST");
      for (const what of undo) await what();
    }
  });
}
