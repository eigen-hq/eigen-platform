// The backup target in plain terms: the kinds and providers the form
// offers, the request it sends, and which check to show while one runs.
import type { components } from "./api/schema";

type Target = components["schemas"]["BackupTarget"];
type Request = components["schemas"]["BackupTargetRequest"];

type Backup = components["schemas"]["Backup"];

// Whether a copy lacks the app's keys: without them a new cell may not open
// the rest (E-501).
export const incomplete = (b: Backup) => b.phase === "Completed" && !b.holds?.includes("keys");

/** plain is what the first setup calls it (E-680). */
export const protocols = [
  { id: "s3", title: "Online storage (S3)", plain: "Online storage", hint: "Hetzner Object Storage, AWS, MinIO", icon: "cloud" },
  { id: "sftp", title: "Storage Box or SFTP", plain: "Storage Box or server", hint: "Hetzner Storage Box, any SSH server", icon: "server" },
  { id: "webdav", title: "WebDAV folder", plain: "Nextcloud folder", hint: "Nextcloud, ownCloud, a NAS", logo: "nextcloud" },
  { id: "smb", title: "SMB share", plain: "Network drive", hint: "A NAS or Windows share in the office", icon: "lan" },
] as const;
type Protocol = (typeof protocols)[number]["id"];

export const hetznerRegions = [
  { id: "fsn1", city: "Falkenstein" },
  { id: "nbg1", city: "Nuremberg" },
  { id: "hel1", city: "Helsinki" },
] as const;

export const hetznerEndpoint = (region: string) => `https://${region}.your-objectstorage.com`;

// A Storage Box (and each sub-account) answers SFTP at its user's host:
// on port 22 as delivered, on port 23 once its SSH support is on. A key
// works on a port only in that port's format (RFC4716 on 22, OpenSSH on
// 23), so a box whose key is set up for 23 can stay there.
const BOX = ".your-storagebox.de";
export const storageBoxHost = (user: string) => `${user.trim()}${BOX}`;

export type TargetForm = {
  protocol: Protocol;
  // S3
  provider: "hetzner" | "other";
  region: string; // Hetzner's
  endpoint: string;
  otherRegion: string;
  bucket: string;
  accessKey: string;
  secretKey: string;
  // SFTP, WebDAV, SMB
  server: "storagebox" | "other"; // SFTP's
  boxPort: "22" | "23"; // a Storage Box's
  url: string; // WebDAV's
  vendor: "nextcloud" | "owncloud" | "other";
  host: string;
  port: string;
  user: string;
  auth: "password" | "key"; // SFTP's
  password: string;
  privateKey: string;
  share: string;
  domain: string;
  prefix: string;
  privateNetwork: boolean; // plain http to a private IP, on purpose (E-68)
};

export const emptyForm = (): TargetForm => ({
  protocol: "s3",
  provider: "hetzner",
  region: "fsn1",
  endpoint: "",
  otherRegion: "",
  bucket: "",
  accessKey: "",
  secretKey: "",
  server: "storagebox",
  boxPort: "22",
  url: "",
  vendor: "nextcloud",
  host: "",
  port: "",
  user: "",
  auth: "password",
  password: "",
  privateKey: "",
  share: "",
  domain: "",
  prefix: "",
  privateNetwork: false,
});

const http = /^http:\/\//i;

/** Plain http is a choice the form asks for; the cell refuses it otherwise. */
export const plainHttp = (f: TargetForm) =>
  (f.protocol === "s3" && f.provider === "other" && http.test(f.endpoint.trim())) || (f.protocol === "webdav" && http.test(f.url.trim()));

/** The request the form sends, with only the chosen kind's values. Pasted
 * keys often end in a line break; a password keeps its spaces. */
export function requestOf(f: TargetForm): Request {
  const prefix = f.prefix.trim().replace(/^\/+|\/+$/g, "") || undefined;
  const privateNetwork = plainHttp(f) && f.privateNetwork ? { privateNetwork: true } : {};
  const port = f.port.trim() ? { port: Number(f.port.trim()) } : {};
  const login = { user: f.user.trim(), password: f.password.replace(/^[\r\n]+|[\r\n]+$/g, "") };
  switch (f.protocol) {
    case "s3": {
      const hetzner = f.provider === "hetzner";
      return {
        type: "s3",
        endpoint: hetzner ? hetznerEndpoint(f.region) : f.endpoint.trim(),
        region: (hetzner ? f.region : f.otherRegion.trim()) || undefined,
        bucket: f.bucket.trim() || undefined, // none: the platform makes one (E-1327)
        accessKey: f.accessKey.trim(),
        secretKey: f.secretKey.trim(),
        prefix,
        ...privateNetwork,
      };
    }
    case "sftp": {
      const where = f.server === "storagebox" ? { host: storageBoxHost(f.user), port: Number(f.boxPort) } : { host: f.host.trim(), ...port };
      const secret = f.auth === "key" ? { privateKey: f.privateKey.trim() } : { password: login.password };
      return { type: "sftp", ...where, user: login.user, ...secret, prefix };
    }
    case "webdav":
      return { type: "webdav", endpoint: f.url.trim(), vendor: f.vendor, ...login, prefix, ...privateNetwork };
    case "smb":
      return { type: "smb", host: f.host.trim(), ...port, share: f.share.trim().replace(/^\/+|\/+$/g, ""), ...login, domain: f.domain.trim() || undefined, prefix };
  }
}

const kinds = {
  s3: "Online storage (S3)",
  sftp: "SFTP server",
  webdav: "WebDAV folder",
  smb: "SMB share",
} as const;

/** What kind of target the cell uses, in plain words. */
export function kindTitle(t: Target): string {
  if (!t.kind) return "Target set";
  if (t.kind === "sftp" && t.host?.endsWith(BOX)) return "Hetzner Storage Box";
  return kinds[t.kind];
}

const at = (t: Target) => (t.check ? Date.parse(t.check.at) : -Infinity);

/** The target to show: the polled one, unless its check is older than the
 * one the admin just asked for (the operator has not taken it up yet). */
export function shown(polled: Target | null, asked: Target | null): Target | null {
  if (!asked?.check || (polled && at(polled) >= at(asked))) return polled;
  return polled ? { ...polled, check: asked.check } : asked;
}

export const checking = (t: Target | null) => t?.check?.state === "checking";

/** What to say while no emergency sheet works (E-905); null while the cell needs none or has one. */
export const sheetGap = (s: components["schemas"]["BackupTarget"]["sheet"]): { say: string; why: string; yes: string } | null =>
  !s || s.current
    ? null
    : s.at
      ? { say: "Your emergency sheet leads to the old backups.", why: "They go to another place now. Take a new sheet and throw the old one away.", yes: "Download the new sheet" }
      : { say: "You have no emergency sheet yet.", why: "If the server is ever gone, this one page brings back everyone, every app and all data. It has to lie outside the cell, so only you can keep it.", yes: "Download it" };

/** Where it belongs, said once it is saved. */
export const KEEP = "The sheet is in your downloads. Put it into your password manager and on a USB stick in the safe: whoever has it can read all your backups.";
