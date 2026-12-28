<script lang="ts">
  // An app of one's own, as whatever it comes: a link to a repository or an image, a
  // name, its files, or a Compose file. It is read first, and nothing is installed
  // before somebody says so.
  import { Input } from "$lib/components/ui/input";
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import { carry, Refused, send } from "$lib/api/write";
  import { fileKind, linkKind, linkOf } from "$lib/own";
  import { Repo, repoOf } from "$lib/repo.svelte";
  import Area from "../../parts/Area.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Tool from "../../parts/Tool.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { go } from "../../shell/router.svelte";
  import RepoFields from "./RepoFields.svelte";

  type Comes = "link" | "file" | "text";
  let comes = $state<Comes>("link"), files = $state<FileList | null>(), text = $state(""), branch = $state(""), folder = $state("");
  const repo = new Repo();
  const kind = $derived(linkKind(repo.url));
  const file = $derived(files?.[0]);
  const archive = $derived(!!file && /\.(zip|tar\.gz|tgz)$/i.test(file.name));
  const wrong = $derived(!file ? "" : !archive && !/\.ya?ml$/i.test(file.name) ? "It takes a .zip, .tar.gz or .tgz with the app's files, or a Compose file." : archive && file.size > 100 * 1024 ** 2 ? "It is larger than 100 MB. Leave out what the app does not need, such as node_modules." : "");
  const says = $derived.by(() => {
    if (!repo.url.trim()) return "Such as github.com/team/app, ghcr.io/team/app:1.2, or just Mattermost.";
    if (kind === "git") return repo.at.path ? `The repository ${repoOf(repo.url).path} at ${repo.at.host}` : "The link still lacks the repository.";
    return kind === "image" ? "A container image, ready to run" : "Looked for in the catalog; if it is not there, an agent finds it.";
  });
  const ready = () => (comes === "link" ? (kind === "git" ? repo.ready : !!repo.url.trim()) : comes === "file" ? !!file && !wrong : !!text.trim());

  export function begin(at: HTMLElement) {
    ask(at, { title: "Bring an app of your own", text: "The platform reads it and says what it found. Nothing is installed before you say so.", yes: "Read it", fields, ready, does });
  }
  async function does() {
    let to = "";
    await carry(async () => (to = await sent()));
    [repo.url, text, branch, folder, files] = ["", "", "", "", null];
    go(to);
  }
  const way = (d: object) => `/apps/on-the-way?open=${encodeURIComponent("name" in d ? String(d.name) : "")}`;
  const typed = (s: string) => s.trim() || undefined;
  async function sent(): Promise<string> {
    if (comes === "file" && archive) return way(await send("post", "/v0/deploys/upload", { query: { file: file!.name, ...(folder.trim() && { path: folder.trim() }) }, file }));
    if (comes !== "link") {
      const said = comes === "file" ? await file!.text() : text;
      if (said.length > 65_536) throw new Refused({ error: "That is too long for a Compose file", detail: "It may have 65,536 characters. Bring the app as an archive instead." });
      return way(await send("post", "/v0/deploys", { body: { kind: fileKind(said), text: said } }));
    }
    const link = repo.url.trim();
    if (kind === "git") return way(await send("post", "/v0/deploys", { body: { kind, url: await repo.open(), ref: typed(branch), path: typed(folder) } }));
    if (kind === "image") return way(await send("post", "/v0/deploys", { body: { kind, url: link } }));
    const known = (await send("get", "/v0/catalog")).find((e) => [e.name, e.title].some((x) => x.toLowerCase() === link.toLowerCase()));
    if (known) return `/catalog?open=${encodeURIComponent(known.name)}`;
    return `/agents?open=${encodeURIComponent((await send("post", "/v0/tasks", { body: { kind: "ask", input: `Install ${link}: find the app and propose its deploy.` } })).name)}`;
  }
  const field = { autocomplete: "off", autocapitalize: "none", spellcheck: false, class: "pointer-coarse:h-9" } as const;
</script>

<Tool label="Bring an app of your own" icon={AddIcon} does={begin} />

{#snippet fields()}
  <Fact label="It comes as">{#snippet control()}<Pick label="It comes as" value={comes} options={[{ value: "link", label: "A link or a name" }, { value: "file", label: "A file", hint: "The app's files as an archive, or its Compose file." }, { value: "text", label: "Text", hint: "A Compose file, pasted." }]} onpick={(to) => void (comes = to)} />{/snippet}</Fact>
  {#if comes === "link"}
    <Fact label="Link or name">{#snippet control()}<Input aria-label="Link or name" placeholder="https://" bind:value={() => repo.url, (v) => (repo.url = linkOf(v))} maxlength={2000} {...field} /><p class="w-full pt-1 text-muted-foreground" aria-live="polite">{says}</p>{/snippet}</Fact>
    {#if kind === "git"}<RepoFields {repo} />{/if}
  {:else if comes === "file"}
    <Fact label="File">{#snippet control()}<Input type="file" aria-label="File" accept=".zip,.tar.gz,.tgz,.yml,.yaml" bind:files class="pointer-coarse:h-9" />{#if wrong}<p class="w-full pt-1 text-muted-foreground">{wrong}</p>{/if}{/snippet}</Fact>
  {:else}
    <Area label="Its text" placeholder={"services:\n  wiki:\n    image: …"} rows={6} most={65_536} exact bind:value={text} />
  {/if}
  {#if comes === "link" && kind === "git" && repo.at.path}
    <Fact label="Branch">{#snippet control()}<Input aria-label="Branch" placeholder="The usual one" bind:value={branch} maxlength={200} {...field} />{/snippet}</Fact>
  {/if}
  {#if (comes === "link" && kind === "git" && repo.at.path) || (comes === "file" && archive)}
    <Fact label="Folder">{#snippet control()}<Input aria-label="Folder" placeholder="Empty: the top one" bind:value={folder} maxlength={200} {...field} />{/snippet}</Fact>
  {/if}
{/snippet}
