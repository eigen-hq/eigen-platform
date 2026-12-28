// Where backups can go: what a person types about a place, and what is asked of the
// platform from it.
import type { components } from "./api/schema";

type S = components["schemas"];
export type Kind = "s3" | "sftp" | "webdav" | "smb";
/** Who keeps it: Hetzner in one of its cities, or somebody else at an address. */
export type At = "fsn1" | "nbg1" | "hel1" | "box" | "other";
export const cities = { fsn1: "Falkenstein", nbg1: "Nuremberg", hel1: "Helsinki" } as const;

export const blank = () => ({ kind: "s3" as Kind, at: "fsn1" as At, address: "", region: "", bucket: "", accessKey: "", secretKey: "", port: "", user: "", signIn: "password" as "password" | "key", password: "", privateKey: "", share: "", domain: "", vendor: "nextcloud" as "nextcloud" | "owncloud" | "other", prefix: "", plain: false });
export type Place = ReturnType<typeof blank>;

/** Its own network may do without encryption, where a person says so. */
export const plainHttp = (p: Place) => /^http:\/\//i.test(p.address.trim()) && (p.kind === "webdav" || (p.kind === "s3" && p.at === "other"));
const url = (s: string) => /^https?:\/\/[^\s/]+/i.test(s.trim());
/** A Storage Box answers at the name of its user. */
const box = (user: string) => `${user.trim()}.your-storagebox.de`;

export function complete(p: Place): boolean {
  if (plainHttp(p) && !p.plain) return false;
  const secret = p.kind === "sftp" && p.signIn === "key" ? !!p.privateKey.trim() : !!p.password;
  if (p.kind === "s3") return (p.at !== "other" || url(p.address)) && !!p.accessKey.trim() && !!p.secretKey.trim();
  if (p.kind === "webdav") return url(p.address) && !!p.user.trim() && secret;
  if (p.kind === "smb") return !!p.address.trim() && !!p.share.trim() && !!p.user.trim() && secret;
  return (p.at === "box" ? /^u\d+(-sub\d+)?$/.test(p.user.trim()) : !!p.address.trim() && !!p.user.trim()) && secret;
}

/** What is asked for. A key copied from a page often ends in a line break; a password keeps its spaces. */
export function asked(p: Place): S["BackupTargetRequest"] {
  const prefix = p.prefix.trim().replace(/^\/+|\/+$/g, "") || undefined;
  const network = plainHttp(p) ? { privateNetwork: true } : {};
  const port = p.port.trim() ? { port: Number(p.port) } : {};
  const login = { user: p.user.trim(), password: p.password.replace(/^[\r\n]+|[\r\n]+$/g, "") };
  if (p.kind === "s3") {
    const hetzner = p.at in cities;
    return { type: "s3", endpoint: hetzner ? `https://${p.at}.your-objectstorage.com` : p.address.trim(), region: (hetzner ? p.at : p.region.trim()) || undefined, bucket: p.bucket.trim() || undefined, accessKey: p.accessKey.trim(), secretKey: p.secretKey.trim(), prefix, ...network };
  }
  if (p.kind === "webdav") return { type: "webdav", endpoint: p.address.trim(), vendor: p.vendor, ...login, prefix, ...network };
  if (p.kind === "smb") return { type: "smb", host: p.address.trim(), ...port, share: p.share.trim().replace(/^\/+|\/+$/g, ""), ...login, domain: p.domain.trim() || undefined, prefix };
  return { type: "sftp", ...(p.at === "box" ? { host: box(p.user), port: Number(p.port || 22) } : { host: p.address.trim(), ...port }), user: login.user, ...(p.signIn === "key" ? { privateKey: p.privateKey.trim() } : { password: login.password }), prefix };
}

/** What a further place is called, and the name it goes by at the platform. */
export function named(p: Place, taken: string[]): { title: string; name: string } {
  const title = p.at in cities ? `Hetzner ${cities[p.at as keyof typeof cities]}` : new URL(p.address.trim()).hostname.slice(0, 60);
  const base = title.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 26).replace(/-+$/, "") || "place";
  let name = base;
  for (let i = 2; taken.includes(name); i++) name = `${base}-${i}`;
  return { title, name };
}

/** What kind of place the main one is. */
export function kindOf(t: S["BackupTarget"]): string | undefined {
  if (t.host?.endsWith(".your-storagebox.de")) return "Hetzner Storage Box";
  return t.kind && { s3: "Cloud storage", sftp: "A server", webdav: "A folder in the cloud", smb: "A network drive" }[t.kind];
}
