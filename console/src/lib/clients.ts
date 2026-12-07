// The assistants that sign in to the cell's MCP endpoint (E-140): the
// clients whose callbacks the cell's sign-in takes, with their marks from
// simple-icons (CC0 drawings; the marks stay Anthropic's trademarks).
import { siClaude, siClaudecode } from "simple-icons";

export type Client = { id: "code" | "claude" | "other"; name: string; where: string; mark?: { path: string; hex: string } };

export const clients: Client[] = [
  { id: "code", name: "Claude Code", where: "In a terminal on your computer", mark: siClaudecode },
  { id: "claude", name: "Claude", where: "On the web, the desktop app and your phone", mark: siClaude },
  { id: "other", name: "Another MCP client", where: "Any client that signs in through the browser" },
];
