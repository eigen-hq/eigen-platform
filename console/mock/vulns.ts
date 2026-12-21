// The nightly scan of the apps' images for known holes (E-606), made up but
// shaped like a real cell's: a Debian-based app with hundreds of minor ones
// and a few serious, one whose update waits for a person, one whose makers
// have not shipped the fix yet, and one image that could not be read.
import type { components } from "../src/lib/api/schema";

type S = components["schemas"];
type Sev = S["Vulnerability"]["severity"];
export type Scan = { check: S["VulnCheck"]; list: S["Vulnerability"][] };

const HOUR = 3600_000;
const at = (ms: number) => new Date(Date.now() - ms).toISOString();
const db = at(9 * HOUR);

// Holes with real-looking words; the rest of each count is filled from the pool.
const named: Record<string, S["Vulnerability"][]> = {
  nextcloud: [
    hole("CVE-2026-137827", "critical", "Apache: a race in host name lookups of HTTP/2 lets an attacker read another visitor's answer", "apache2", "2.4.71-1~deb13u1", "2.4.72-1~deb13u1"),
    hole("CVE-2026-6653", "critical", "libxml2: a crafted XML file crashes the process that reads it", "libxml2", "2.12.7+dfsg-2.1+deb13u3"),
    hole("CVE-2026-31170", "high", "ImageMagick: a crafted image writes past a buffer while a preview is made", "imagemagick-7-common", "7.1.1.43+dfsg1-1", "7.1.1.43+dfsg1-1+deb13u2"),
    hole("CVE-2026-22801", "high", "SQLite: a crafted query reads memory it should not", "libsqlite3-0", "3.46.1-7", "3.46.1-7+deb13u1"),
  ],
  vaultwarden: [
    hole("CVE-2026-44120", "critical", "OpenSSL: a crafted certificate lets an attacker run code during the handshake", "libssl3t64", "3.5.1-1", "3.5.4-1~deb13u1"),
    hole("CVE-2026-40311", "high", "glibc: a long name in a lookup overflows a buffer", "libc6", "2.41-12", "2.41-12+deb13u1"),
  ],
  memos: [
    hole("GO-2026-4401", "high", "net/http: a crafted request makes the server use all its memory", "stdlib", "1.25.3", "1.25.5", "gobinary"),
    hole("GO-2026-4417", "high", "crypto/x509: a crafted certificate chain takes minutes to check", "stdlib", "1.25.3", "1.25.5", "gobinary"),
  ],
  forgejo: [hole("CVE-2026-29018", "high", "BusyBox: a crafted archive writes outside the folder it unpacks into", "busybox", "1.37.0-r18")],
};

const pool: [string, string, string][] = [
  ["libtiff6", "a crafted TIFF image reads past its buffer", "4.7.0-3"],
  ["binutils", "a crafted object file crashes the linker", "2.44-3"],
  ["libexpat1", "deeply nested XML uses all memory", "2.7.1-2"],
  ["perl-base", "a crafted regular expression takes very long", "5.40.1-6"],
  ["libgnutls30t64", "a crafted handshake message crashes the server", "3.8.9-3"],
  ["libcurl4t64", "a redirect may send a password to another host", "8.14.1-2"],
  ["libpython3.13-stdlib", "a crafted archive writes outside its folder", "3.13.5-2"],
  ["libheif1", "a crafted image crashes the decoder", "1.19.8-1"],
];

function hole(id: string, severity: Sev, title: string, name: string, installed: string, fixed?: string, kind = "debian"): S["Vulnerability"] {
  return { id, severity, title, fixable: !!fixed, packages: [{ name, installed, ...(fixed ? { fixed } : {}), kind }] };
}

/** The holes of an app to its counts: the named ones, then the pool. */
function fill(app: string, counts: S["VulnCounts"], fixable: S["VulnCounts"]): S["Vulnerability"][] {
  const out = [...(named[app] ?? [])];
  let n = 0;
  for (const sev of ["critical", "high", "medium", "low", "unknown"] as const) {
    let have = out.filter((v) => v.severity === sev).length;
    let fix = out.filter((v) => v.severity === sev && v.fixable).length;
    while (have < (counts[sev] ?? 0)) {
      const [name, what, installed] = pool[n % pool.length]!;
      const isFix = fix < (fixable[sev] ?? 0);
      out.push(hole(`CVE-2026-${String(20011 + n * 37).padStart(5, "0")}`, sev, `${name}: ${what}`, name, installed, isFix ? `${installed}+deb13u1` : undefined));
      have++, (fix += isFix ? 1 : 0), n++;
    }
  }
  const rank = (s: Sev) => ["unknown", "low", "medium", "high", "critical"].indexOf(s);
  return out.sort((a, b) => rank(b.severity) - rank(a.severity) || Number(b.fixable) - Number(a.fixable) || a.id.localeCompare(b.id));
}

function scan(app: string, image: string, os: string, counts: S["VulnCounts"], fixable: S["VulnCounts"], update?: string): [string, Scan] {
  return [app, { list: fill(app, counts, fixable), check: { at: at(5 * HOUR), database: db, counts, fixable, ...(update ? { update } : {}), images: [{ image, os, counts, fixable }] } }];
}

export const vulnScans = (): Record<string, Scan> => ({
  ...Object.fromEntries([
    scan("nextcloud", "docker.io/library/nextcloud@sha256:7c1e05a9", "debian 13.8", { critical: 2, high: 72, medium: 179, low: 282, unknown: 82 }, { critical: 1, high: 9, medium: 26, low: 25, unknown: 46 }, "33.0.3"),
    scan("vaultwarden", "ghcr.io/dani-garcia/vaultwarden@sha256:0d9e3a71", "debian 13.6", { critical: 1, high: 4, medium: 31, low: 58 }, { critical: 1, high: 3, medium: 12 }, "1.36.1"),
    scan("memos", "docker.io/neosmemo/memos@sha256:51ab9c0e", "alpine 3.22.2", { high: 6, medium: 1, low: 1, unknown: 1 }, { high: 6, medium: 1, unknown: 1 }),
    scan("forgejo", "code.forgejo.org/forgejo/forgejo@sha256:9e41aa2b", "alpine 3.22.2", { high: 1, medium: 4, low: 2 }, { medium: 2 }),
    scan("bookstack", "lscr.io/linuxserver/bookstack@sha256:3b7f0c19", "alpine 3.22.2", { medium: 3, low: 5 }, { medium: 1 }),
    scan("hedgedoc", "quay.io/hedgedoc/hedgedoc@sha256:a20c71d4", "debian 13.8", { medium: 7, low: 19, unknown: 3 }, { medium: 2 }),
    scan("outline", "docker.io/outlinewiki/outline@sha256:5f0e2b88", "debian 13.8", { low: 6 }, {}),
    scan("meet", "docker.io/jitsi/web@sha256:c19d4e70", "debian 13.8", { medium: 2, low: 11 }, {}),
  ]),
  // Its scan ran short of the most a scan may take (E-613).
  survey: {
    list: [],
    check: {
      at: at(3 * HOUR),
      database: db,
      images: [{ image: "docker.io/martialblog/limesurvey@sha256:5d02c7e1", unread: "Its scan ran out of memory: it needs more than the 2 GiB a scan may take. Nothing else was affected. A new version of the app is scanned again by itself." }],
    },
  },
  // One of its images waited for room; the other was scanned.
  huddle: {
    list: fill("huddle", { medium: 3, low: 7 }, { medium: 1 }),
    check: {
      at: at(5 * HOUR),
      database: db,
      counts: { medium: 3, low: 7 },
      fixable: { medium: 1 },
      images: [
        { image: "docker.io/livekit/livekit-server@sha256:b0d5e14b", os: "alpine 3.22.2", counts: { medium: 3, low: 7 }, fixable: { medium: 1 } },
        { image: "registry.cell-system/apps/huddle@sha256:4e1a9c02", unread: "Its scan waited 15 minutes for room: it needs 1 GiB of memory, and no machine had that much free. It tries again in a day; more memory on a machine lets it run sooner. Details: 0/2 nodes are available: 1 Insufficient memory, 1 node(s) didn't match Pod's node affinity/selector." },
      ],
    },
  },
  paperless: {
    list: [],
    check: { at: at(5 * HOUR), database: db, images: [{ image: "ghcr.io/paperless-ngx/paperless-ngx@sha256:88d1e2f0", unread: "It holds more than the 4096 MiB the check reads." }] },
  },
});

export const vulnDatabase = (): S["Vulnerabilities"]["database"] => ({ built: db, stale: false, scanned: at(5 * HOUR) });

export const vulnLimits =
  "Only vulnerabilities someone reported are known. Holes of the Linux kernel an image carries are left out: no app runs its own kernel. A fix in a newer package reaches the app with a version of the app that carries it.";
