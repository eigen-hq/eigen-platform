// The assistants that sign in to the cell's MCP endpoint (E-140, E-423):
// the common ones of each kind, with their steps for this cell. The cell
// knows none of them: each registers by the standard (E-433), and these are
// only the steps. Their marks are in logos.ts; the
// marks stay their owners' trademarks. Steps take the marks of agents'
// prose: **a label in the client**, `a value` (copyable when it has a
// space, slash, colon or dot).

import type { components } from "./api/schema";

export type Kind = "chat" | "editor" | "cli" | "other";
export type File = { path: string; text: string; how?: string };
type Step = {
  title: string;
  text?: string;
  /** The one value the step is about, as a box with a copy button. */
  copy?: { value: string; label: string };
  /** A link the client opens to add the cell in one click. */
  install?: { href: string; label: string };
  /** A file to paste, shown with its colors. */
  file?: File;
  /** The same by hand, one click deeper. */
  alt?: File;
};
export type Client = {
  id: string;
  name: string;
  /** The name it had until lately, so people find it by either. */
  was?: string;
  kind: Kind;
  /** The name its mark is filed under in logos.ts; none shows the spark. */
  logo: string;
  where: string;
  /** Its maker's own page on adding an MCP server. */
  docs?: string;
  steps: (url: string) => Step[];
  /** What the client itself may stop, in plain words. */
  trouble?: string;
};
/** A common assistant that cannot sign in to the cell today, and why. */
export type Unsupported = { id: string; name: string; logo: string; why: string };

export const kinds: { id: Kind; name: string }[] = [
  { id: "chat", name: "Chat apps" },
  { id: "editor", name: "Code editors" },
  { id: "cli", name: "Command line" },
  { id: "other", name: "Something else" },
];

const json = (v: unknown) => JSON.stringify(v, null, 2) + "\n";
const signIn = "Sign in with your cell account and agree once.";

export const clients: Client[] = [
  {
    id: "chatgpt",
    name: "ChatGPT",
    kind: "chat",
    logo: "openai",
    where: "On chatgpt.com, in Business, Enterprise and Edu workspaces",
    docs: "https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt",
    steps: (url) => [
      {
        title: "Add the cell as a plugin.",
        text: "On chatgpt.com, open **Plugins**, click **+** and choose **Add custom MCP server**. Name it `cell` and enter this address under **Connection**:",
        copy: { value: url, label: "address" },
      },
      {
        title: "Sign in.",
        text: `Choose OAuth as the authentication, tick the acknowledgement and click **Create as a plugin**. Install the plugin: ChatGPT opens the cell's sign-in page. ${signIn} In a new chat, mention \`@cell\` to use it.`,
      },
    ],
    trouble:
      "You see no **Add custom MCP server**: in a Business workspace only admins and owners create such plugins, and in Enterprise and Edu an admin grants the permission **Create plugins with MCPs**. ChatGPT Pro uses only the read tools of a custom server, and the phone app cannot add one.",
  },
  {
    id: "claude",
    name: "Claude",
    kind: "chat",
    logo: "claude",
    where: "On claude.ai, the desktop app and your phone",
    docs: "https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp",
    steps: (url) => [
      {
        title: "Add a custom connector.",
        text: "In Claude, open **Settings**, then **Connectors**, and add a custom connector with this address:",
        copy: { value: url, label: "address" },
      },
      {
        title: "Sign in.",
        text: `Click **Connect**: Claude opens the cell's sign-in page. ${signIn} Claude's apps on your computer and phone use it too.`,
      },
    ],
    trouble:
      "On a Team or Enterprise plan an owner adds the connector once under **Organization settings**, **Connectors** (**Add**, **Custom**, **Web**); then each person connects it. A Free account holds one custom connector.",
  },
  {
    id: "mistral",
    name: "Mistral Vibe",
    was: "Le Chat",
    kind: "chat",
    logo: "mistralai",
    where: "On chat.mistral.ai, formerly Le Chat; an admin adds it",
    docs: "https://docs.mistral.ai/vibe/work/web/connectors/mcp-connectors",
    steps: (url) => [
      {
        title: "Add a custom connector.",
        text: "On chat.mistral.ai, open **Connectors**, click **+ Add Connector** and open the **Custom MCP Connector** tab. Name it `cell` and enter this address as the server URL:",
        copy: { value: url, label: "address" },
      },
      {
        title: "Sign in.",
        text: `Click **Connect**: Vibe finds the cell's sign-in by itself and opens it. ${signIn}`,
      },
    ],
    trouble: "Only an admin adds a custom connector. On the Free, Pro and Student plans the account's owner is its admin.",
  },
  {
    id: "perplexity",
    name: "Perplexity",
    kind: "chat",
    logo: "perplexity",
    where: "On perplexity.ai, for you or your organization",
    docs: "https://www.perplexity.ai/help-center/en/articles/13915507-adding-custom-remote-connectors",
    steps: (url) => [
      {
        title: "Add a custom connector.",
        text: "In Perplexity, open **Plugins** in the sidebar, click **Add custom**, then **Add MCP connector**, and choose **Remote**. Name it `cell` and enter this address as the MCP server URL:",
        copy: { value: url, label: "address" },
      },
      {
        title: "Sign in.",
        text: `Under **Advanced** keep OAuth as the authentication and Streamable HTTP as the transport, tick the acknowledgement and add it. Perplexity opens the cell's sign-in page. ${signIn}`,
      },
    ],
    trouble:
      "In an organization, an admin first turns on **Allow members to add custom connectors** under **Organization settings**, **Connectors**: it is off at first.",
  },
  {
    id: "langdock",
    name: "Langdock",
    kind: "chat",
    logo: "langdock",
    where: "On app.langdock.com: chats, agents and Langdock Code",
    docs: "https://docs.langdock.com/en/using-langdock/guides/integrations/mcp/mcp",
    steps: (url) => [
      {
        title: "Add the cell as a remote MCP server.",
        text: "In Langdock, open **Plugins** in the sidebar, click **Create** and choose **Connect remote MCP**. Enter this address as the **Server URL**:",
        copy: { value: url, label: "address" },
      },
      {
        title: "Sign in.",
        text: `Choose **OAuth 2.0 (CIMD)** as the **Authentication method** and click **Create and connect**: Langdock opens the cell's sign-in page. ${signIn} Then click **List Server Features**, tick the tools you want and save.`,
      },
      {
        title: "Use it in a chat or in Langdock Code.",
        text: "Mention the cell with `@`, or just ask. Langdock Code uses the same connection, so there is nothing more to set up for it.",
      },
    ],
    trouble:
      "Only Editors and Admins add an integration (the permission **Create integrations**); a member asks an admin. Each colleague then connects with their own account. If Langdock refuses **CIMD**, choose **OAuth 2.0 (Dynamic Client Registration)** instead.",
  },
  {
    id: "devin",
    name: "Devin Desktop",
    was: "Windsurf",
    kind: "editor",
    logo: "devin",
    where: "The desktop app, formerly Windsurf",
    docs: "https://docs.devin.ai/desktop/devin-local/customizations",
    steps: (url) => [
      {
        title: "Add the cell to your MCP servers.",
        text: "Open the file `~/.config/devin/mcp_config.json` (on Windows `%APPDATA%\\devin\\mcp_config.json`) and put the cell in it, next to the servers it lists:",
        file: { path: "mcp_config.json", text: json({ mcpServers: { cell: { url } } }) },
      },
      {
        title: "Sign in.",
        text: `Open **Customize** in the agent sidebar and click **MCPs**. When \`cell\` shows **Needs authentication**, click **Authenticate**: your browser opens the cell's sign-in page. ${signIn}`,
      },
    ],
  },
  {
    id: "grok",
    name: "Grok Build",
    was: "Cursor",
    kind: "editor",
    logo: "grok",
    where: "The desktop app, formerly Cursor",
    docs: "https://docs.grok.com/build/agents-window/mcp",
    steps: (url) => [
      {
        title: "Add the cell.",
        text: "Click the button: Grok Build opens and asks you to install the server `cell`.",
        install: {
          href: `cursor://anysphere.cursor-deeplink/mcp/install?name=cell&config=${encodeURIComponent(btoa(JSON.stringify({ url })))}`,
          label: "Add to Grok Build",
        },
        alt: { path: "~/.cursor/mcp.json", text: json({ mcpServers: { cell: { url } } }) },
      },
      {
        title: "Sign in.",
        text: `When Grok Build first uses the server, your browser opens the cell's sign-in page. ${signIn} The server shows under **Customize**.`,
      },
    ],
  },
  {
    id: "vscode",
    name: "VS Code",
    kind: "editor",
    logo: "vscode",
    where: "Visual Studio Code with GitHub Copilot",
    docs: "https://code.visualstudio.com/docs/agent-customization/mcp-servers",
    steps: (url) => [
      {
        title: "Add the cell.",
        text: "Click the button: VS Code opens the server `cell` for you to review and install.",
        install: {
          href: `vscode:mcp/install?${encodeURIComponent(JSON.stringify({ name: "cell", type: "http", url }))}`,
          label: "Install in VS Code",
        },
        alt: { path: ".vscode/mcp.json", text: json({ servers: { cell: { type: "http", url } } }), how: "Or add it to a workspace by hand" },
      },
      {
        title: "Sign in.",
        text: `When the server starts, VS Code asks to sign in: allow it, and your browser opens the cell's sign-in page. ${signIn} Use it in Copilot Chat in agent mode.`,
      },
    ],
  },
  {
    id: "zed",
    name: "Zed",
    kind: "editor",
    logo: "zedindustries",
    where: "The editor",
    docs: "https://zed.dev/docs/ai/mcp",
    steps: (url) => [
      {
        title: "Add the cell.",
        text: "In Zed, open **Settings**, then **AI** and **MCP Servers**, click **Add Server**, then **Add Remote Server**, and enter this address:",
        copy: { value: url, label: "address" },
        alt: { path: "settings.json", text: json({ context_servers: { cell: { url } } }) },
      },
      {
        title: "Sign in.",
        text: `Zed finds the cell's sign-in by itself and opens it in your browser. ${signIn}`,
      },
    ],
  },
  {
    id: "code",
    name: "Claude Code",
    kind: "cli",
    logo: "claudecode",
    where: "In a terminal on your computer",
    docs: "https://code.claude.com/docs/en/mcp",
    steps: (url) => [
      {
        title: "Add the cell to Claude Code.",
        text: "In a terminal on your computer:",
        copy: { value: `claude mcp add --transport http cell ${url}`, label: "command" },
      },
      {
        title: "Sign in.",
        text: `Start Claude Code and type \`/mcp\`, choose \`cell\` and sign in. Your browser opens the cell's sign-in page. ${signIn}`,
      },
    ],
  },
  {
    id: "codex",
    name: "Codex",
    kind: "cli",
    logo: "openai",
    where: "OpenAI's coding agent, in a terminal",
    docs: "https://learn.chatgpt.com/docs/extend/mcp?surface=cli",
    steps: (url) => [
      {
        title: "Add the cell to Codex.",
        text: "In a terminal on your computer:",
        copy: { value: `codex mcp add cell --url ${url}`, label: "command" },
        alt: { path: "~/.codex/config.toml", text: `[mcp_servers.cell]\nurl = "${url}"\n` },
      },
      {
        title: "Sign in.",
        text: `Codex opens the cell's sign-in page right after adding it. ${signIn} To sign in again later: \`codex mcp login cell\``,
      },
    ],
  },
  {
    id: "gemini",
    name: "Gemini CLI",
    kind: "cli",
    logo: "googlegemini",
    where: "Google's agent, in a terminal",
    docs: "https://github.com/google-gemini/gemini-cli/blob/main/docs/tools/mcp-server.md",
    steps: (url) => [
      {
        title: "Add the cell to Gemini CLI.",
        text: "In a terminal on your computer:",
        copy: { value: `gemini mcp add --transport http --scope user cell ${url}`, label: "command" },
        alt: { path: "~/.gemini/settings.json", text: json({ mcpServers: { cell: { httpUrl: url } } }) },
      },
      {
        title: "Sign in.",
        text: `Start Gemini CLI and type \`/mcp auth cell\`: your browser opens the cell's sign-in page. ${signIn}`,
      },
    ],
    trouble: "It needs a browser on the same computer: over SSH it cannot sign in.",
  },
  {
    id: "copilot",
    name: "GitHub Copilot CLI",
    kind: "cli",
    logo: "githubcopilot",
    where: "GitHub Copilot, in a terminal",
    docs: "https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-mcp-servers",
    steps: (url) => [
      {
        title: "Add the cell to Copilot CLI.",
        text: "In a terminal on your computer:",
        copy: { value: `copilot mcp add --transport http cell ${url}`, label: "command" },
        alt: { path: "~/.copilot/mcp-config.json", text: json({ mcpServers: { cell: { type: "http", url, tools: ["*"] } } }) },
      },
      {
        title: "Sign in.",
        text: `Start Copilot CLI and type \`/mcp auth cell\`: your browser opens the cell's sign-in page. ${signIn}`,
      },
    ],
  },
  {
    id: "opencode",
    name: "opencode",
    kind: "cli",
    logo: "opencode",
    where: "The open source agent, in a terminal",
    docs: "https://opencode.ai/docs/mcp-servers/",
    steps: (url) => [
      {
        title: "Add the cell to opencode.json.",
        text: "In your project's `opencode.json`, put the cell under its MCP servers:",
        file: { path: "opencode.json", text: json({ $schema: "https://opencode.ai/config.json", mcp: { servers: { cell: { type: "remote", url } } } }) },
      },
      {
        title: "Sign in.",
        text: `In a terminal: \`opencode mcp auth cell\`. Your browser opens the cell's sign-in page. ${signIn}`,
      },
    ],
  },
  {
    id: "other",
    name: "Another MCP client",
    kind: "other",
    logo: "",
    where: "Any client that signs in through the browser",
    steps: (url) => [
      {
        title: "Add the cell as an MCP server.",
        text: "Over HTTP (streamable HTTP), with this address:",
        copy: { value: url, label: "address" },
      },
      {
        title: "Sign in in the browser.",
        text: `The client finds the cell's sign-in and registers by itself (OAuth dynamic client registration). A web app's sign-in page names it by its address, such as \`app.example.com\`; one on your computer by its own name. ${signIn}`,
      },
    ],
    trouble: "A client that asks for a client ID and secret instead of registering by itself cannot sign in yet.",
  },
];

export const unsupported: Unsupported[] = [
  {
    id: "gemini-app",
    name: "Gemini app",
    logo: "googlegemini",
    why: "Google lets only personal Google accounts in the US add a custom connector to the Gemini app; work and school accounts cannot. Gemini CLI connects: it is under Command line.",
  },
  {
    id: "jetbrains",
    name: "JetBrains AI Assistant",
    logo: "jetbrains",
    why: "AI Assistant does not sign in to an MCP server through the browser yet; JetBrains tracks it as LLM-25012. Until then, run Claude Code, Codex, Gemini CLI or GitHub Copilot CLI in the IDE's terminal.",
  },
  {
    id: "m365",
    name: "Microsoft 365 Copilot",
    logo: "microsoftcopilot",
    why: "Microsoft 365 Copilot takes an MCP server only as an agent your Microsoft 365 admin deploys, and its sign-in needs a client secret that the cell gives no assistant. GitHub Copilot connects: VS Code under Code editors, or GitHub Copilot CLI.",
  },
];

export const clientById = (id: string): Client | undefined => clients.find((c) => c.id === id);

/**
 * The known client a signed-in assistant's name speaks of, for its logo: the
 * longest name it holds ("Codex on this computer"), or a client's id as a
 * label of the host it is named by ("app.langdock.com", E-433).
 */
export const clientNamed = (name: string): Client | undefined => {
  const lower = name.toLowerCase();
  const labels = lower.split(" ").filter((w) => w.includes(".")).flatMap((w) => w.split("."));
  return clients
    .filter((c) => c.id !== "other" && (lower.includes(c.name.toLowerCase()) || labels.includes(c.id)))
    .sort((a, b) => b.name.length - a.name.length)[0];
};

/** A few names as a sentence: "A", "A and B", "A, B and 2 more". */
export function names(list: string[]): string {
  if (list.length <= 2) return list.join(" and ");
  return list.length === 3 ? `${list[0]}, ${list[1]} and ${list[2]}` : `${list[0]}, ${list[1]} and ${list.length - 2} more`;
}

type Own = components["schemas"]["MyAssistant"]["state"];
const OWN: Record<Own, string> = {
  off: "Let your assistant work in your name.",
  waiting: "Your assistant waits for room.",
  starting: "Your assistant is starting.",
  running: "Your assistant works in your name.",
  paused: "Your assistant is paused.",
  stopped: "Your assistant is stopped.",
  noAddress: "Your assistant cannot reach you.",
  signedOut: "Your assistant is signed out.",
  failed: "Your assistant does not start.",
  removing: "Your assistant is being removed.",
};
/** Who works in the person's name: the assistants they connected, and their own in the cell only while it runs. */
export function atWork(connected: string[], own: Own = "off"): string {
  const all = [...new Set(connected)];
  if (!all.length) return OWN[own];
  if (own === "running") all.push("your own");
  // The headline is read at a glance: many names, or long ones, are a number there.
  if (all.length > 1 && all.join().length > 36) return `${all.length} assistants work in your name.`;
  return `${names(all)} ${all.length === 1 ? "works" : "work"} in your name.`;
}
