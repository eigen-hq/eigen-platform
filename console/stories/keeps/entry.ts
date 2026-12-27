// An app of the catalog the way another cell may still have it: in an older
// version than the catalog has today.
import { execFileSync } from "node:child_process";

// Named here, since what a test deletes may only ever be in the world: never
// in the cell another setting on this computer points to.
const world = new URL("../../../bin/world/kubeconfig", import.meta.url).pathname;
export const kubectl = (args: string[], input?: string) => execFileSync("../bin/kubectl", ["--kubeconfig", world, ...args], { input, encoding: "utf8", cwd: new URL("../..", import.meta.url).pathname });

export type App = {
  metadata: { name: string };
  spec: { title: string; version: string; digests?: Record<string, string>; access: { subdomain: string }; source: { image?: { repository: string; tag?: string; containers?: { repository?: string; tag?: string }[] } } };
};

/** An entry of the catalog, in the version it has there or in another one. */
export function entry(name: string, version?: string): App {
  const made = JSON.parse(kubectl(["create", "--dry-run=client", "-o", "json", "-f", `../catalog/${name}/manifest.yaml`])) as App;
  if (!version) return made;
  made.spec.version = version;
  delete made.spec.digests;
  // What comes in several images names each by its digest beside the version.
  for (const c of made.spec.source.image?.containers ?? []) if (c.tag?.includes(".app.version")) c.tag = c.tag.replace(/@.*$/, "");
  return made;
}
