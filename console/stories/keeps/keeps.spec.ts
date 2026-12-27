// What a company puts into an app of the catalog is still there after an
// update and comes back from a backup (docs/testing.md, "What an app keeps").
// The app is the real one here, with its real database: somebody works in the
// version before, the cell updates it and backs it up, all of it goes, and the
// cell brings it back from the backup alone.
import { execFileSync } from "node:child_process";
import { writeFileSync } from "node:fs";
import { anna, app as at, ask, expect, lea, open, phaseOf, removeApp, runsForReal, tonightsUpdates } from "../people.ts";
import { test } from "../story.ts";
import { apps, type Work } from "./apps.ts";

// Named here, since what this test deletes may only ever be in the world: never
// in the cell another setting on this computer points to.
const world = new URL("../../../bin/world/kubeconfig", import.meta.url).pathname;
const kubectl = (args: string[], input?: string) => execFileSync("../bin/kubectl", ["--kubeconfig", world, ...args], { input, encoding: "utf8", cwd: new URL("../..", import.meta.url).pathname });

type App = {
  metadata: { name: string };
  spec: { title: string; version: string; digests?: Record<string, string>; access: { subdomain: string }; source: { image?: { repository: string; tag?: string; containers?: { repository?: string; tag?: string }[] } } };
};

/** An entry of the catalog, in the version it has there or in another one. */
function entry(name: string, version?: string): App {
  const made = JSON.parse(kubectl(["create", "--dry-run=client", "-o", "json", "-f", `../catalog/${name}/manifest.yaml`])) as App;
  if (!version) return made;
  made.spec.version = version;
  delete made.spec.digests;
  // What comes in several images names each by its digest beside the version.
  for (const c of made.spec.source.image?.containers ?? []) if (c.tag?.includes(".app.version")) c.tag = c.tag.replace(/@.*$/, "");
  return made;
}

/** Fetches its images before the cell waits for them. */
function fetchImages({ spec }: App) {
  const image = spec.source.image!;
  // A container without an image of its own takes the app's.
  for (const { repository, tag } of [image, ...(image.containers ?? []).filter((c) => c.repository)] as { repository: string; tag?: string }[]) {
    const name = `${repository}:${(tag ?? spec.version).replace(/{{ *\.app\.version *}}/, spec.version)}`;
    const pinned = repository === image.repository && spec.digests?.[spec.version] ? `${name}@${spec.digests[spec.version]}` : name;
    try {
      execFileSync("docker", ["image", "inspect", pinned], { stdio: "ignore" });
    } catch {
      execFileSync("docker", ["pull", "-q", pinned], { stdio: ["ignore", "ignore", "inherit"] });
    }
  }
}

/** Lays what the app fetches at its first start into its volume. */
function lay(name: string, { image, volume, into, from, as }: NonNullable<Work["fetches"]>) {
  const claims = new URL("../../../bin/world/claims", import.meta.url).pathname;
  const to = ["/claims", `app-${name}`, volume, into].filter(Boolean).join("/");
  const put = `until [ -d ${to} ]; do sleep 1; done; ${as ? `cat >${to}/${as}` : `tar xz -C ${to}`}`;
  const fetched = 'curl -fsSL "$1" | docker run --rm -i -u 0 --entrypoint sh -v "$2:/claims" "$3" -c "$4"';
  for (const url of from) execFileSync("bash", ["-o", "pipefail", "-c", fetched, "lay", url, claims, image, put], { stdio: ["ignore", "ignore", "inherit"] });
}

const wanted = process.env.APP?.split(" ").filter(Boolean) ?? Object.keys(apps);
for (const name of wanted) {
  test(`${name} keeps what people put into it`, async ({ browser }) => {
    test.setTimeout(45 * 60_000);
    const slow = { timeout: 15 * 60_000, intervals: [2000] };
    const { before, fetches, fill, see } = apps[name]!;
    const now = entry(name), old = entry(name, before);
    const boss = await open(browser, anna);
    const ready = () => expect.poll(() => phaseOf(boss, name), slow).toBe("Ready");
    const through = async (change: { name: string }) => {
      await expect.poll(async () => (await ask<{ phase: string }>(boss, "GET", `/v0/changes/${change.name}`)).phase, slow).toMatch(/Succeeded|Failed|RolledBack|Rejected/);
      const how = await ask<{ phase: string; message?: string }>(boss, "GET", `/v0/changes/${change.name}`);
      expect(how.phase, how.message).toBe("Succeeded");
    };
    /** Somebody comes to the app anew, over the cell's sign-in. */
    const comes = async (who = lea) => {
      const page = await open(browser, who);
      // The door still answers for a moment after a change is through (E-1061).
      await expect(async () => expect((await page.goto(at(now.spec.access.subdomain)))?.headers()["cell-door"]).toBeUndefined()).toPass({ timeout: 120_000 });
      return page;
    };

    const remove = async () => {
      await removeApp(boss, name);
      await expect.poll(() => kubectl(["get", "namespace", `app-${name}`, "--ignore-not-found", "-o", "name"]), slow).toBe("");
    };

    if (await phaseOf(boss, name)) await remove(); // left by a run with KEEP
    await runsForReal(`app-${name}`);
    let has: never; // what an app keeps is known to its own lines alone
    try {
      await test.step(`people work in ${before}`, async () => {
        fetchImages(old);
        kubectl(["create", "-f", "-"], JSON.stringify(old));
        if (fetches) {
          await expect.poll(() => kubectl(["-n", `app-${name}`, "get", "pvc", fetches.volume, "--ignore-not-found", "-o", "jsonpath={.status.phase}"]), slow).toBe("Bound");
          lay(name, fetches);
        }
        await ready();
        has = (await fill(comes)) as never;
        await see(comes, has);
      });
      await test.step(`the cell updates it to ${now.spec.version}`, async () => {
        fetchImages(now);
        await tonightsUpdates();
        const change = (await ask<{ name: string; app: string; action: string }[]>(boss, "GET", "/v0/changes")).find((c) => c.app === name && c.action === "update");
        expect(change, "the cell takes the newer version by itself").toBeTruthy();
        await through(change!);
        await see(comes, has);
      });
      await test.step("it is backed up, and all of it goes", async () => {
        const { backups } = await ask<{ backups: { name: string }[] }>(boss, "POST", "/v0/backups", { apps: [name] });
        await expect.poll(async () => (await ask<{ name: string; phase: string }[]>(boss, "GET", "/v0/backups")).find((b) => b.name === backups[0]!.name)?.phase, slow).toBe("Completed");
        await remove();
      });
      await test.step("the cell brings it back from the backup alone", async () => {
        await ask(boss, "POST", "/v0/move-in/backups");
        await expect.poll(async () => (await ask<{ looking: boolean; apps: { name: string }[] }>(boss, "GET", "/v0/move-in/backups")).apps.map((a) => a.name), slow).toContain(name);
        await ask(boss, "POST", "/v0/move-in", { backups: true });
        await expect.poll(() => phaseOf(boss, name), slow).toBe("Ready");
        await see(comes, has);
      });
      await test.step("people go on working in it", async () => {
        await see(comes, (await fill(comes)) as never);
      });
    } catch (e) {
      // What the app said goes with it.
      for (const pod of kubectl(["-n", `app-${name}`, "get", "pods", "-o", "name"]).split("\n").filter(Boolean)) {
        for (const before of [[], ["--previous"]]) {
          try {
            writeFileSync(test.info().outputPath(`${pod.replace("/", "-")}${before.join("")}.log`), kubectl(["-n", `app-${name}`, "logs", pod, "--all-containers", "--tail=400", ...before]));
          } catch {
            // One that has not started has said nothing.
          }
        }
      }
      throw e;
    } finally {
      // What does not go here must not hide what went wrong above; the next run takes it away.
      if (!process.env.KEEP && (await phaseOf(boss, name))) await removeApp(boss, name).catch(console.error);
    }
  });
}
