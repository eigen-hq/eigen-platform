// Read access to private Git repositories (E-499), without a look: what the
// forms that ask for it share.
import { repo, type GitAccess } from "./adapted";
import { api, must } from "./api/client";

const read = async (url: string): Promise<GitAccess> => must(await api.GET("/v0/git-access", { params: { query: { url } } }));
const https = (url: string) => /^https?:/i.test(url.trim());

/** Access to one repository: a token over https, or a key the cell makes
 * over ssh. It goes into the cell and nobody reads it back; onread hears
 * once the cell can read the repository. */
export class ReadAccess {
  #url: () => string;
  #onread: (a: GitAccess) => void;
  #picked = $state<"token" | "key" | null>(null);
  token = $state("");
  user = $state("");
  /** The host wants a user name beside the token. */
  named = $state(false);
  key = $state<GitAccess | null>(null);
  busy = $state(false);
  failed = $state<unknown>(null);
  /** Why the host did not let the cell in, in words. */
  refused = $state("");

  constructor(url: () => string, onread: (a: GitAccess) => void) {
    this.#url = url;
    this.#onread = onread;
  }

  at = $derived.by(() => repo(this.#url()));
  way = $derived.by(() => this.#picked ?? (https(this.#url()) ? "token" : "key"));
  /** The same repository's link for the way picked. */
  link = $derived.by(() => {
    const url = this.#url().trim();
    if ((this.way === "token") === https(url)) return url;
    return this.way === "key" ? `ssh://git@${this.at.host}/${this.at.path}.git` : `https://${this.at.host}/${this.at.path}`;
  });

  pick = (way: "token" | "key") => {
    this.#picked = way;
    this.refused = "";
    this.failed = null;
  };

  async #ask(what: () => Promise<GitAccess>) {
    if (this.busy) return;
    this.busy = true;
    this.failed = null;
    this.refused = "";
    try {
      const a = await what();
      if (a.read === "yes") {
        this.token = "";
        this.#onread(a);
        return;
      }
      const away = a.read === "away" ? `${this.at.host} does not answer: ${a.why}` : "";
      if (a.way === "key") {
        if (this.key?.url === a.url) this.refused = away || "Not yet: the host does not let this key in. Add it to the repository, then check again.";
        this.key = a;
      } else this.refused = away || "The host does not let this token in, or there is no repository at the link. Check the link and that the token may read this repository.";
    } catch (e) {
      this.failed = e;
    } finally {
      this.busy = false;
    }
  }

  /** Gives the token to the cell, or has it make its key. */
  save = () =>
    this.#ask(async () => {
      const token = this.token.trim();
      const user = this.user.trim();
      return must(await api.PUT("/v0/git-access", { body: { url: this.link, ...(this.way === "token" ? { token, ...(user ? { user } : {}) } : {}) } }));
    });
  /** Asks again once the key was added to the repository. */
  check = () => this.#ask(() => read(this.link));
  /** Enter in a field: the forms stand inside another form, so they are none themselves. */
  enter = (e: KeyboardEvent) => {
    if (e.key !== "Enter") return;
    e.preventDefault();
    if (this.token.trim()) this.save();
  };
}

/** A link being typed: once it stands still, the cell says whether it can read it. */
export class RepoLink {
  url = $state("");
  seen = $state<GitAccess | null>(null);
  looking = $state(false);
  failed = $state<unknown>(null);
  typed = $derived(this.url.trim());
  at = $derived(repo(this.typed));

  constructor() {
    $effect(() => {
      const u = this.typed;
      this.seen = null;
      this.failed = null;
      if (!this.at.path || !this.at.host) return;
      const t = setTimeout(async () => {
        this.looking = true;
        try {
          const a = await read(u);
          if (u === this.typed) this.seen = a;
        } catch (e) {
          if (u === this.typed) this.failed = e;
        } finally {
          this.looking = false;
        }
      }, 500);
      return () => clearTimeout(t);
    });
  }

  /** The link to go on with: with access given over the other way, that way's. */
  get readable() {
    return this.seen && https(this.typed) !== https(this.seen.url) ? this.seen.url : this.typed;
  }
}
