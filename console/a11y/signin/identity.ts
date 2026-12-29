// What the pages of the way in need around them: people and programs in the
// identity, made as the platform makes them, and somewhere their mail goes.
import { randomBytes } from "node:crypto";
import { mkdtempSync, readdirSync, readFileSync, renameSync, rmSync, writeFileSync } from "node:fs";
import { createServer, type AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";

const URL_ = process.env.IDENTITY_URL!, realm = `${URL_}/admin/realms/cell`;
export const PASSWORD = "a short sentence works";

let token = "";
async function call(method: string, path: string, body?: unknown) {
  if (!token) {
    const r = await fetch(`${URL_}/realms/cell/protocol/openid-connect/token`, { method: "POST", body: new URLSearchParams({ grant_type: "client_credentials", client_id: "cell-platform", client_secret: process.env.IDENTITY_SECRET! }) });
    token = ((await r.json()) as { access_token: string }).access_token;
  }
  const r = await fetch(realm + path, { method, headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" }, body: body ? JSON.stringify(body) : undefined });
  if (!r.ok && r.status !== 409) throw new Error(`${method} ${path}: ${r.status} ${await r.text()}`);
  return r;
}

const otp = (label: string) => ({ type: "otp", userLabel: label, secretData: `{"value":"not a secret"}`, credentialData: `{"subType":"totp","digits":6,"counter":0,"period":30,"algorithm":"HmacSHA1"}` });
export const FIRST = { name: "Phone" }, NAMELESS = { name: "" };

/** Someone new for each page: a wrong code locks an account for a while. */
export async function person({ phones = [] as { name: string }[], known = false, must = [] as string[], attributes = {} as Record<string, string> } = {}) {
  const username = `p-${randomBytes(5).toString("hex")}`;
  // Who is a machine to the cell is not asked for a second factor.
  const r = await call("POST", "/users", { username, firstName: "Lena", email: `${username}@cell.test`, enabled: true, requiredActions: must, attributes: { ...(known ? { "cell-machine": "true" } : {}), ...attributes }, credentials: [{ type: "password", value: PASSWORD }, ...phones.map((p) => otp(p.name))] });
  return { username, id: r.headers.get("location")!.split("/").pop()! };
}

/** The mail with the link of an invitation goes out as the platform sends it. */
export const invite = (id: string) => call("PUT", `/users/${id}/execute-actions-email?client_id=a11y&redirect_uri=${encodeURIComponent(`${URL_}/back`)}&lifespan=3600`, ["UPDATE_PASSWORD"]);

/** Takes every mail and keeps it as a file, since each worker of the tests is a program of its own. */
async function post() {
  const at = mkdtempSync(join(tmpdir(), "mail-"));
  let n = 0;
  const server = createServer((s) => {
    let said = "", data = false;
    s.write("220 test\r\n");
    s.on("error", () => {});
    s.on("data", (d) => {
      said += d.toString("latin1");
      if (data) {
        const end = said.indexOf("\r\n.\r\n");
        if (end < 0) return;
        // Whole or not at all: who looks for their mail in this moment would find half of it.
        const mail = join(at, `${n++}`);
        writeFileSync(mail, said.slice(0, end));
        renameSync(mail, `${mail}.eml`);
        [said, data] = ["", false];
        return void s.write("250 ok\r\n");
      }
      for (let i; !data && (i = said.indexOf("\r\n")) >= 0; ) {
        const line = said.slice(0, i).toUpperCase();
        said = said.slice(i + 2);
        data = line === "DATA";
        s.write(data ? "354 go on\r\n" : line === "QUIT" ? "221 bye\r\n" : "250 ok\r\n");
      }
    });
  });
  await new Promise<void>((done) => server.listen(0, done));
  process.env.MAILS = at;
  return { port: (server.address() as AddressInfo).port, close: () => (server.close(), rmSync(at, { recursive: true })) };
}

/** The page of the mail to somebody, once it is there. */
export async function mailTo(name: string) {
  const at = process.env.MAILS!;
  for (let i = 0; i < 100; i++, await new Promise((r) => setTimeout(r, 100)))
    for (const f of readdirSync(at).filter((f) => f.endsWith(".eml"))) {
      const mail = readFileSync(join(at, f), "latin1"), html = mail.includes(name) && mail.split(/Content-Type: text\/html[^\n]*\r\n(?:[A-Z][^\n]*\r\n)*\r\n/i)[1];
      if (html) return Buffer.from(html.split("\r\n--")[0]!.replace(/=\r\n/g, "").replace(/=([0-9A-F]{2})/g, (_, x) => String.fromCharCode(parseInt(x, 16))), "latin1").toString("utf8");
    }
  throw new Error(`no mail to ${name}`);
}

/** Once before all tests: the programs one signs in to, the company's name, and where mail goes. */
export default async function ready() {
  const { port, close } = await post();
  const app = { enabled: true, publicClient: true, standardFlowEnabled: true, redirectUris: [`${URL_}/*`], baseUrl: `${URL_}/` };
  await call("POST", "/clients", { ...app, clientId: "a11y", name: "Eigen Start" });
  // An assistant as internal/keycloak/assistants.go makes one.
  await call("POST", "/client-scopes", { name: "rights", protocol: "openid-connect", attributes: { "display.on.consent.screen": "true", "consent.screen.text": "${assistantScopeConsentText}" } });
  await call("POST", "/clients", { ...app, clientId: "cell-assistant-a11y", name: "Claude Code on this computer", consentRequired: true, defaultClientScopes: ["profile", "email", "rights"], attributes: { "policy.uri": "https://assistant.example/privacy" } });
  await call("PUT", "", { resetPasswordAllowed: true, loginWithEmailAllowed: true, displayNameHtml: "Bäckerei Krume", smtpServer: { host: process.env.MAIL_HOST ?? "host.docker.internal", port: String(port), from: "it@cell.test" } });
  return close;
}
