// Lets a test person at one problem of docs/problems.md and says how well it
// was solved (make problems RUN=P5). The run makes the situation, writes what
// the person gets to read, waits for them, and looks at the cell afterwards.
import { chmodSync, copyFileSync, existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { setTimeout as wait } from "node:timers/promises";
import { test } from "@playwright/test";
import { fresh, mailsTo, open } from "../stories/people.ts";
import { german } from "./given.ts";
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
const model = async (q = "", method = "GET") => (await (await fetch(`${control}/model/open${q}`, { method })).json()) as unknown[];

for (const [id, how] of problems) {
  const p = entries.get(id)!;
  test(`${id} ${p.says}`, async ({ browser }) => {
    const all = `${process.env.PROBLEMS_OUT ?? "/tmp/problems"}/${id}`;
    mkdirSync(all, { recursive: true });
    const run = Math.max(0, ...readdirSync(all).map(Number).filter(Boolean)) + 1, dir = `${all}/${run}`;
    mkdirSync(`${dir}/model`, { recursive: true });
    const undo: (() => Promise<unknown>)[] = [];
    try {
      const facts = await how.given({ browser, undo: (what) => undo.unshift(what) });
      const role = persons[p.who]!;
      if (role.is !== peter) await german(browser, role.is);
      const page = await (role.is === peter ? fresh : open)(browser, { ...role.is, language: "de-DE" }, p.device);
      await page.goto(how.at());
      // From here on a stand-in answers for the AI in the product.
      await model("?live=true", "POST");
      undo.unshift(async () => {
        await model("?live=false", "POST");
        writeFileSync(`${dir}/model/ende`, "");
      });
      copyFileSync(new URL("./standin.py", import.meta.url), `${dir}/model/standin.py`);
      writeFileSync(`${dir}/model/denk`, `#!/bin/sh\nWORLD_CONTROL=${control} exec python3 "$(dirname "$0")/standin.py" "$@"\n`);
      chmodSync(`${dir}/model/denk`, 0o755);
      let quiet = 0;
      const thinking = async () => {
        // The agent may ask the model again a moment after an answer.
        for (quiet = 0; quiet < 3; await wait(500)) quiet = (await model()).length ? 0 : quiet + 1;
      };
      const from = Date.now();
      const { steps, answer } = await hand(
        { page, dir, home: how.at(), phone: p.device === "phone", mails: () => mailsTo(role.is), files: how.files?.(facts) ?? {}, thinking },
        () => {
          writeFileSync(`${dir}/brief.md`, brief(p, role, dir, how.knows?.(facts) ?? ""));
          console.log(`READY ${id} ${dir}/brief.md`);
        },
      );
      let state: true | string = "";
      for (const until = Date.now() + 30_000; state !== true && Date.now() < until; await wait(1000)) state = await how.solved(facts, { answer }).catch((e: Error) => e.message.split("\n")[0]!);
      const solved = state === true, counted = count(steps, how.first, solved);
      const itself = solved && !!(await how.itself?.(facts));
      const result = { id, run, says: p.says, who: p.who, device: p.device, start: p.start, target: p.target, criterion: p.solved, way: how.way, solved: state, itself, ...counted, ...level(counted, solved, itself, how.way), answer, seconds: Math.round((Date.now() - from) / 1000), modelTurns: turns(`${dir}/model`) };
      writeFileSync(`${dir}/result.json`, JSON.stringify(result, null, 1));
      writeFileSync(`${dir}/index.html`, protocol(result, steps));
      console.log(`RESULT ${id} run ${run}: level ${result.level} of ${p.target}, ${result.because}. ${dir}/index.html`);
    } finally {
      for (const what of undo) await what();
    }
  });
}

/** How many pieces of a conversation the stand-in was shown. */
const turns = (dir: string) => (existsSync(`${dir}/shown.json`) ? (JSON.parse(readFileSync(`${dir}/shown.json`, "utf8")) as string[]).length : 0);
