// An AI assistant somebody uses at home connects to the cell the way Claude
// or ChatGPT do: it finds the sign-in, registers, asks its person in their
// browser and then speaks MCP with what they may do.
import { createHash, randomBytes } from "node:crypto";
import type { Page } from "@playwright/test";
import { app, signIn, type Person } from "./people.ts";

export type Tool = { name: string; description?: string; inputSchema: { properties?: Record<string, unknown>; required?: string[] }; annotations?: { readOnlyHint?: boolean } };
export type Assistant = {
  tools: Tool[];
  /** What the cell says of itself and of whom the assistant works for. */
  hello: string;
  /** What the tool answers, as the text the assistant reads, and whether that is a refusal. */
  call(tool: string, input?: Record<string, unknown>): Promise<{ said: string; refused: boolean }>;
};

const back = "http://localhost:33418/callback";

/** Connects an assistant to the cell as this person, whose browser this is. */
export async function connectAssistant(page: Page, who: Person, name = "Claude"): Promise<Assistant> {
  const ask = page.request;
  const json = async <T>(url: string, more?: Parameters<typeof ask.fetch>[1]) => {
    const r = await ask.fetch(url, more);
    if (!r.ok()) throw new Error(`${url}: ${r.status()} ${await r.text()}`);
    return (await r.json()) as T;
  };
  const mcp = `${app("mcp")}/mcp`;
  const refused = await ask.post(mcp, { data: {} });
  const about = /resource_metadata="([^"]+)"/.exec(refused.headers()["www-authenticate"] ?? "")?.[1];
  if (refused.status() !== 401 || !about) throw new Error(`the MCP address does not say where to sign in: ${refused.status()}`);
  const { resource, authorization_servers } = await json<{ resource: string; authorization_servers: string[] }>(about);
  const issuer = new URL(authorization_servers[0]!);
  const found = await json<Record<"registration_endpoint" | "authorization_endpoint" | "token_endpoint", string>>(`${issuer.origin}/.well-known/oauth-authorization-server${issuer.pathname}`);
  const { client_id } = await json<{ client_id: string }>(found.registration_endpoint, { method: "POST", data: { client_name: name, redirect_uris: [back] } });

  const secret = randomBytes(32).toString("base64url"), state = randomBytes(8).toString("hex");
  await page.route(`${back}**`, (r) => r.fulfill({ body: "You can close this page." }));
  await page.goto(
    `${found.authorization_endpoint}?${new URLSearchParams({
      response_type: "code", client_id, redirect_uri: back, state, resource, scope: "openid profile email offline_access",
      code_challenge: createHash("sha256").update(secret).digest("base64url"), code_challenge_method: "S256",
    })}`,
  );
  // They are signed in here, and it asks for the password all the same (E-1142).
  await signIn(page, who);
  const [answer] = await Promise.all([page.waitForRequest((r) => r.url().startsWith(back)), page.locator("[name=accept]").click()]);
  const code = new URL(answer.url()).searchParams;
  if (code.get("state") !== state || !code.get("code")) throw new Error(`the sign-in answered the assistant with ${code}`);
  const { access_token } = await json<{ access_token: string }>(found.token_endpoint, {
    method: "POST", form: { grant_type: "authorization_code", client_id, redirect_uri: back, code: code.get("code")!, code_verifier: secret, resource },
  });

  let id = 0, session = "";
  const say = async <T>(method: string, params: unknown = {}): Promise<T> => {
    const r = await ask.post(mcp, {
      headers: { authorization: `Bearer ${access_token}`, accept: "application/json, text/event-stream", ...(session ? { "mcp-session-id": session, "mcp-protocol-version": "2025-06-18" } : {}) },
      data: { jsonrpc: "2.0", method, params, ...(method.startsWith("notifications/") ? {} : { id: ++id }) },
    });
    if (!r.ok()) throw new Error(`${method}: ${r.status()} ${await r.text()}`);
    session ||= r.headers()["mcp-session-id"] ?? "";
    const text = await r.text();
    if (!text) return undefined as T;
    // One answer, or a stream whose last event holds it.
    const last = text.startsWith("{") ? text : text.split("\n").findLast((l) => l.startsWith("data:"))!.slice(5);
    const said = JSON.parse(last) as { result: T; error?: { message: string } };
    if (said.error) throw new Error(`${method}: ${said.error.message}`);
    return said.result;
  };
  const { instructions: hello = "" } = await say<{ instructions?: string }>("initialize", { protocolVersion: "2025-06-18", capabilities: {}, clientInfo: { name, version: "1" } });
  await say("notifications/initialized");
  const { tools } = await say<{ tools: Tool[] }>("tools/list");
  return {
    tools,
    hello,
    call: async (tool, input = {}) => {
      const { content, isError } = await say<{ content: { text?: string }[]; isError?: boolean }>("tools/call", { name: tool, arguments: input });
      return { said: content.map((c) => c.text ?? "").join("\n"), refused: isError === true };
    },
  };
}
