<script lang="ts">
  // Anything an app comes as becomes a deploy: a link to a repository or
  // an image, an archive of its files, or a Compose file or manifest. The
  // platform reads it, says what it found and waits for its start on the
  // deploy's page (E-186).
  import Failure from "../lib/ui/Failure.svelte";
  import { api, must } from "../lib/api/client";
  import { fileKind, linkKind, made, uploadProblem, type Deploy } from "../lib/deploy";
  import { size } from "../lib/files";
  import { sourceMark } from "../lib/logos";
  import { MAX_CHARS } from "../lib/package";
  import { itemPath } from "../lib/route";
  import { repo, type GitAccess } from "../lib/adapted";
  import { utf8 } from "../lib/text";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Mark from "../lib/ui/Mark.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";
  import AlreadyHere from "./AlreadyHere.svelte";
  import Access from "./GitAccess.svelte";

  let { onnavigate }: { onnavigate: (href: string) => void } = $props();
  let what = $state<"link" | "archive" | "file">("link");
  let link = $state("");
  let ref = $state("");
  let folder = $state("");
  let archive = $state<File | null>(null);
  let text = $state("");
  let as = $state<"detect" | "compose" | "manifest">("detect");
  let busy = $state(false);
  let failed = $state<unknown>("");

  const kind = $derived(linkKind(link));
  // A private repository asks for access before it is read (E-499).
  let closed = $state("");
  const locked = $derived(!!closed && closed === link.trim());
  function opened(a: GitAccess) {
    if (a.url.startsWith("ssh:") !== /^(ssh:|[\w.-]+@)/.test(link.trim())) link = a.url;
    closed = "";
    send();
  }
  // What the link reads as, said back while it is typed: the host's mark
  // and the repository, the image and its tag, or a name to look up.
  const seen = $derived.by(() => {
    const l = link.trim();
    if (!l) return null;
    if (kind === "git") {
      const { host, path } = /^https?:\/\/[^/]+\/?$/i.test(l) ? { host: l.replace(/^https?:\/\/|\/$/gi, ""), path: "" } : repo(l);
      const name = { "github.com": "GitHub", "gitlab.com": "GitLab", "codeberg.org": "Codeberg" }[host.toLowerCase()] ?? host;
      return { mark: sourceMark("git", l), text: path ? `A repository on ${name}` : `A link to ${name}`, detail: path };
    }
    if (kind === "image") {
      const at = l.lastIndexOf(":") > l.lastIndexOf("/") ? l.lastIndexOf(":") : -1;
      const repo = at > 0 ? l.slice(0, at) : l;
      const registry = /^[^/]+[.:][^/]*\//.test(repo) ? repo.split("/")[0] : "Docker Hub";
      return { mark: sourceMark("image"), text: `An image from ${registry}`, detail: at > 0 ? `tag ${l.slice(at + 1)}` : "the latest tag" };
    }
    return { mark: undefined, text: "A name: the catalog's app of that name, else Ops finds it and proposes its deploy", detail: "" };
  });
  // A file dropped anywhere on the form: an archive or a Compose file or manifest.
  let over = $state(false);
  async function drop(e: DragEvent) {
    e.preventDefault();
    over = false;
    const f = e.dataTransfer?.files[0];
    if (!f) return;
    // Any archive goes to the upload, which says which kinds it takes;
    // anything else must be a Compose file or manifest, read as UTF-8.
    if (/\.(zip|tar|tar\.\w+|tgz|gz|bz2|xz|7z|rar)$/i.test(f.name)) {
      what = "archive";
      archive = f;
      failed = "";
    } else {
      what = "file";
      await load(f);
    }
  }
  const problem = $derived(
    what === "archive" && archive ? uploadProblem(archive) : what === "file" && [...text].length > MAX_CHARS ? "The file is longer than 65,536 characters." : "",
  );
  const ready = $derived(!problem && (what === "link" ? !!link.trim() : what === "archive" ? !!archive : !!text.trim()));

  let picked = $state("");
  async function pick(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (f) await load(f);
  }
  async function load(f: File) {
    try {
      text = await utf8(f);
      picked = f.name;
      failed = "";
    } catch (err) {
      failed = err;
    }
  }

  function submit(e: SubmitEvent) {
    e.preventDefault();
    send();
  }
  async function send() {
    if (busy || !ready) return;
    busy = true;
    failed = "";
    try {
      let d: Deploy;
      const path = folder.trim() || undefined;
      if (what === "archive" && archive) {
        const file = archive;
        d = must(await api.POST("/v0/deploys/upload", { params: { query: { file: file.name, path } }, body: "", bodySerializer: () => file, headers: { "Content-Type": "application/octet-stream" } }));
      } else if (what === "link" && kind === "name") {
        // A name (E-355): the catalog's app of that name, else Ops finds it
        // and proposes its deploy for the person to approve.
        const wanted = link.trim();
        const hit = must(await api.GET("/v0/catalog")).find((e) => [e.name, e.title].some((x) => x?.toLowerCase() === wanted.toLowerCase()));
        if (hit) d = made(must(await api.POST("/v0/deploys", { body: { kind: "catalog", catalog: hit.name } })));
        else if (/^[a-z0-9][a-z0-9_-]*$/.test(wanted) && !must(await api.GET("/v0/models")).configured) {
          // No agent to ask: a lowercase word is an image of Docker Hub, as before.
          d = made(must(await api.POST("/v0/deploys", { body: { kind: "image", url: wanted } })));
        } else {
          const t = must(await api.POST("/v0/tasks", { body: { kind: "ask", input: `Install ${wanted}: find the app and propose its deploy.` } }));
          onnavigate(itemPath("/agents", t.name));
          return;
        }
      } else if (what === "link") {
        const url = link.trim();
        if (kind === "git" && must(await api.GET("/v0/git-access", { params: { query: { url } } })).read === "private") {
          closed = url;
          return;
        }
        d = made(must(await api.POST("/v0/deploys", { body: kind === "git" ? { kind, url, ref: ref.trim() || undefined, path } : { kind: "image", url } })));
      } else {
        d = made(must(await api.POST("/v0/deploys", { body: { kind: as === "detect" ? fileKind(text) : as, text } })));
      }
      onnavigate(itemPath("/deploys", d.name));
    } catch (err) {
      failed = err;
    } finally {
      busy = false;
    }
  }
</script>

<form
  class="deploy"
  class:over
  onsubmit={submit}
  ondragover={(e) => {
    if (e.dataTransfer?.types.includes("Files")) {
      e.preventDefault();
      over = true;
    }
  }}
  ondragleave={(e) => {
    if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node | null)) over = false;
  }}
  ondrop={drop}
>
  <Segmented bind:value={what} label="What you have" options={[["link", "A link"], ["archive", "Its files"], ["file", "A file"]]} />
  {#if what === "link"}
    <label class="field">The app's name, its repository or its image
      <span class="smart">
        <span class="lead" aria-hidden="true">{#if seen?.mark}<Mark mark={seen.mark} size={16} />{:else}<Icon name={kind === "name" && link.trim() ? "spark" : "search"} size={16} />{/if}</span>
        <input bind:value={link} autocomplete="off" spellcheck="false" placeholder="Mattermost, https://codeberg.org/team/wiki or ghcr.io/team/wiki:2.1" aria-describedby="deploy-seen" />
      </span></label>
    <p class="seen" id="deploy-seen" aria-live="polite">
      {#if seen}{seen.text}{#if seen.detail}<span class="mono">{seen.detail}</span>{/if}{:else}Paste a link, type a name, or drop a file here.{/if}
    </p>
    <AlreadyHere text={link} />
    {#if link.trim() && kind === "git" && !locked}
      <div class="pair">
        <label class="field">Branch, tag or commit<input class="mono" bind:value={ref} autocomplete="off" spellcheck="false" placeholder="the default branch, or what the link shows" /></label>
        <label class="field">Folder of the app<input class="mono" bind:value={folder} autocomplete="off" spellcheck="false" placeholder="the top" /></label>
      </div>
    {/if}
  {:else if what === "archive"}
    <label class="zone" class:has={!!archive}>
      <span class="zi" aria-hidden="true"><Icon name={archive ? "box" : "attach"} size={20} /></span>
      {#if archive}
        <strong>{archive.name}</strong><small>{size(archive.size)}. Drop or choose another to replace it.</small>
      {:else}
        <strong>Drop the app's files here</strong><small>A .zip, .tar.gz or .tgz, up to 100 MB, or choose it</small>
      {/if}
      <input class="pick" type="file" accept=".zip,.tar.gz,.tgz" onchange={(e) => (archive = e.currentTarget.files?.[0] ?? null)} />
    </label>
    <label class="field">Folder of the app<input class="mono" bind:value={folder} autocomplete="off" spellcheck="false" placeholder="the top" /></label>
  {:else}
    <label class="zone slim" class:has={!!picked}>
      <span class="zi" aria-hidden="true"><Icon name="file" size={18} /></span>
      {#if picked}
        <strong>{picked}</strong><small>Read below. Drop or choose another to replace it.</small>
      {:else}
        <strong>Drop a Compose file or App manifest here</strong><small>or choose it, or paste it below</small>
      {/if}
      <input class="pick" type="file" accept=".yml,.yaml,text/yaml" onchange={pick} />
    </label>
    <label class="field">Its text
      <textarea class="mono" bind:value={text} rows="8" spellcheck="false" placeholder={"services:\n  wiki:\n    image: ..."}></textarea></label>
    {#if text.trim()}
      <Segmented
        bind:value={as}
        label="Read it as"
        options={[["detect", fileKind(text) === "compose" ? "Compose (detected)" : "App manifest (detected)"], ["compose", "Compose"], ["manifest", "App manifest"]]}
      />
    {/if}
  {/if}
  {#if problem}<p class="problem">{problem}</p>{/if}
  <div class="go">
    <Button type="submit" disabled={busy || !ready}>{busy ? "Sending" : what === "link" && kind === "name" ? "Find it" : "Read it"}</Button>
    <span class="hint">The platform reads it and prepares the app. Nothing is installed before you say Install.</span>
  </div>
  {#if failed}<div class="failbox"><Failure error={failed} /></div>{/if}
</form>
{#if locked}<div class="locked"><Access url={link.trim()} onread={opened} /></div>{/if}

<style>
  .deploy {
    display: grid;
    gap: 14px;
    justify-items: stretch;
  }
  .locked {
    margin-top: 14px;
  }
  .deploy > :global(.seg) {
    justify-self: start;
  }
  .deploy.over {
    outline: 2px dashed var(--color-agent);
    outline-offset: 8px;
    border-radius: var(--radius-box);
  }
  .smart {
    position: relative;
    display: block;
  }
  .lead {
    position: absolute;
    left: 12px;
    top: 50%;
    display: grid;
    place-items: center;
    width: 18px;
    height: 18px;
    margin-top: -9px;
    color: var(--color-muted);
    pointer-events: none;
  }
  .smart input {
    width: 100%;
    padding-left: 38px;
  }
  .seen {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: -6px 0 0;
    font-size: 12.5px;
    color: var(--color-text);
  }
  .seen .mono {
    color: var(--color-ink);
  }
  .zone {
    position: relative;
    display: grid;
    justify-items: center;
    gap: 4px;
    padding: 26px 16px;
    border: 1.5px dashed var(--color-line-strong);
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
    text-align: center;
    cursor: pointer;
    transition: border-color 0.16s ease;
  }
  .zone.slim {
    padding: 16px;
  }
  .zone:hover,
  .zone.has,
  .deploy.over .zone {
    border-color: var(--color-ink);
  }
  .zone:focus-within {
    outline: 2px solid var(--color-agent);
    outline-offset: 2px;
  }
  .zi {
    display: grid;
    place-items: center;
    width: 38px;
    height: 38px;
    margin-bottom: 4px;
    border-radius: 12px;
    background: var(--color-tile);
    color: var(--color-ink);
  }
  .zone strong {
    font-size: 14px;
    font-weight: 600;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .zone small {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  /* The real file input covers the zone: a click or a drop on it picks. */
  .pick {
    position: absolute;
    inset: 0;
    opacity: 0;
    cursor: pointer;
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
  .pair {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  .hint {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .problem {
    margin: 0;
    font-size: 13px;
    color: var(--color-warn-ink);
  }
  .failbox {
    margin: 0;
  }
  @media (prefers-reduced-motion: reduce) {
    .zone {
      transition: none;
    }
  }
  @media (max-width: 860px) {
    .deploy.over {
    outline: 2px dashed var(--color-agent);
    outline-offset: 8px;
    border-radius: var(--radius-box);
  }
  .smart {
    position: relative;
    display: block;
  }
  .lead {
    position: absolute;
    left: 12px;
    top: 50%;
    display: grid;
    place-items: center;
    width: 18px;
    height: 18px;
    margin-top: -9px;
    color: var(--color-muted);
    pointer-events: none;
  }
  .smart input {
    width: 100%;
    padding-left: 38px;
  }
  .seen {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: -6px 0 0;
    font-size: 12.5px;
    color: var(--color-text);
  }
  .seen .mono {
    color: var(--color-ink);
  }
  .zone {
    position: relative;
    display: grid;
    justify-items: center;
    gap: 4px;
    padding: 26px 16px;
    border: 1.5px dashed var(--color-line-strong);
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
    text-align: center;
    cursor: pointer;
    transition: border-color 0.16s ease;
  }
  .zone.slim {
    padding: 16px;
  }
  .zone:hover,
  .zone.has,
  .deploy.over .zone {
    border-color: var(--color-ink);
  }
  .zone:focus-within {
    outline: 2px solid var(--color-agent);
    outline-offset: 2px;
  }
  .zi {
    display: grid;
    place-items: center;
    width: 38px;
    height: 38px;
    margin-bottom: 4px;
    border-radius: 12px;
    background: var(--color-tile);
    color: var(--color-ink);
  }
  .zone strong {
    font-size: 14px;
    font-weight: 600;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .zone small {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  /* The real file input covers the zone: a click or a drop on it picks. */
  .pick {
    position: absolute;
    inset: 0;
    opacity: 0;
    cursor: pointer;
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
  }
  .pair {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  .failbox :global(.failure) {
    margin: 0;
  }
</style>
