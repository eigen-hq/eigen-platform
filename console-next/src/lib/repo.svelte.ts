// The link to a Git repository as it is typed, and whether the platform may read it.
// A private one it reads with a token a person makes there, or with a key of its own.
import type { components } from "./api/schema";
import { Refused, send } from "./api/write";

type Access = components["schemas"]["GitAccess"];
const https = (url: string) => /^https?:/i.test(url);

/** Host and path of a repository's link, over https or ssh. */
export function repoOf(url: string): { host: string; path: string } {
  const m = /^(?:https?:\/\/|ssh:\/\/(?:[^@/]+@)?|[\w.-]+@)([^/:]+)(?::\d+)?[/:](.+)$/.exec(url.trim());
  return m ? { host: m[1]!.toLowerCase(), path: m[2]!.replace(/\.git$|\/$/g, "") } : { host: "", path: "" };
}
/** Where one makes a token that only reads one repository. */
export function tokenAt(host: string): string {
  if (host === "github.com") return "On GitHub: Settings, Developer settings, Fine-grained tokens. Pick this repository alone and give it Contents, read-only.";
  if (host.includes("gitlab")) return "On GitLab: the project's Settings, Access tokens, with the role Reporter and the scope read_repository.";
  if (host === "codeberg.org" || /forgejo|gitea|^git\./.test(host)) return "On Forgejo or Gitea: your Settings, Applications, a token that may only read repositories.";
  return "Where it is kept, make an access token that may only read this repository.";
}

export class Repo {
  url = $state("");
  way = $state<"token" | "key">("token");
  token = $state("");
  user = $state("");
  /** What the platform found; for the link as it was then. */
  seen = $state.raw<Access>();
  #of = $state("");
  at = $derived(repoOf(this.url));
  /** It may not be read yet: the link asks for a token or a key. */
  locked = $derived(!!this.seen && this.#of === this.url.trim() && this.seen.read === "private");

  constructor(url = "") {
    this.url = url;
  }

  /** The same repository's link for the way it is read. */
  get link() {
    const url = this.url.trim();
    if ((this.way === "token") === https(url)) return url;
    return this.way === "key" ? `ssh://git@${this.at.host}/${this.at.path}.git` : `https://${this.at.host}/${this.at.path}`;
  }
  /** Whether what it still needs from a person is there. */
  get ready() {
    return !!this.at.path && (!this.locked || (this.way === "token" ? !!this.token.trim() : !!this.seen?.publicKey));
  }
  #found(a: Access) {
    [this.seen, this.#of] = [a, this.url.trim()];
    return a.read;
  }
  /** With a key: the platform makes one, and its public half goes to the repository. */
  pick = async (way: "token" | "key") => {
    this.way = way;
    if (way === "key") this.#found(await send("put", "/v0/git-access", { body: { url: this.link } }));
  };

  /** The link the platform can read; until then it says what is missing. */
  async open(): Promise<string> {
    const away = () => new Refused({ error: `${this.at.host} does not answer`, detail: "Look whether the link is right, or try again in a moment.", raw: this.seen?.why });
    if (!this.locked) {
      this.way = https(this.url.trim()) ? "token" : "key";
      const read = this.#found(await send("get", "/v0/git-access", { query: { url: this.link } }));
      if (read === "yes") return this.link;
      if (read === "away") throw away();
      if (this.way === "key" && !this.seen?.publicKey) await this.pick("key");
      throw new Refused({ error: "The platform may not read it yet", detail: "It is private, or the link is wrong. Let it read this one repository: it never changes anything there." });
    }
    const token = this.token.trim(), user = this.user.trim();
    const read = this.#found(await (this.way === "token" ? send("put", "/v0/git-access", { body: { url: this.link, token, ...(user && { user }) } }) : send("get", "/v0/git-access", { query: { url: this.link } })));
    if (read === "away") throw away();
    if (read !== "yes") throw new Refused(this.way === "token" ? { error: "This token does not open it", detail: "Look whether it may read this repository, and whether the link is right." } : { error: "The key does not open it yet", detail: "Add it to the repository first, then try again." });
    this.token = "";
    return this.link;
  }
}
