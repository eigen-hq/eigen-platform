<script lang="ts">
  // Where an app's new versions come from: the catalog, or a repository; and taking
  // them from another one from now on. The app keeps its data and its settings.
  import DotsIcon from "phosphor-svelte/lib/DotsThreeVerticalIcon";
  import ForgetIcon from "phosphor-svelte/lib/TrashIcon";
  import KeyIcon from "phosphor-svelte/lib/KeyIcon";
  import RepoIcon from "phosphor-svelte/lib/GitBranchIcon";
  import { Input } from "$lib/components/ui/input";
  import { read } from "$lib/api/read.svelte";
  import { carry, send } from "$lib/api/write";
  import { linkOf, madeBy } from "$lib/own";
  import { Repo, repoOf } from "$lib/repo.svelte";
  import type { App } from "$lib/say";
  import Fact from "../../parts/Fact.svelte";
  import More, { type Deed } from "../../parts/More.svelte";
  import Pick from "../../parts/Pick.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { go } from "../../shell/router.svelte";
  import RepoFields from "./RepoFields.svelte";

  let { a, title, sets }: { a: App; title: string; sets: boolean } = $props();
  const deploys = read("/v0/deploys");
  const from = $derived(madeBy(deploys.value, a)?.input);
  const url = $derived(from?.kind === "git" ? from.url : undefined);
  const says = $derived(url ? repoOf(url).path || url : a.catalog ? "The catalog" : from?.kind === "image" ? from.url : from?.kind === "upload" ? `Files that were uploaded${from.file ? `: ${from.file}` : ""}` : from?.kind === "compose" ? "A Compose file" : "");

  let repo = $state.raw(new Repo()), follow = $state<"releases" | "commits">("releases"), branch = $state(""), apply = $state<"wait" | "apply">("wait");
  const change = (at: HTMLElement) => {
    repo = new Repo();
    ask(at, {
      title: `Take ${title} from a repository`,
      text: `The platform reads and builds it, then shows you what changes. ${title} keeps its data, its settings and who opens it, is backed up first, and goes back by itself if the new one does not start.`,
      yes: "Read it",
      fields: whole,
      ready: () => repo.ready,
      does: async () => {
        let next = "";
        await carry(async () => {
          const d = await send("put", "/v0/apps/{name}/source", { at: { name: a.name }, body: { url: await repo.open(), follow, ...(follow === "commits" && branch.trim() && { ref: branch.trim() }), ...(!a.owner && { apply }) } });
          next = d.name;
        });
        go(`/apps/on-the-way?open=${encodeURIComponent(next)}`);
      },
    });
  };
  const renew = (at: HTMLElement) => {
    repo = new Repo(url);
    ask(at, { title: "May the platform still read it?", text: "It looks now. If a token ran out or a key is gone, it asks you for a new one here.", yes: "Look", fields: only, ready: () => repo.ready, does: async () => void (await repo.open()) });
  };
  const forget = (at: HTMLElement) =>
    ask(at, { title: "Forget the token or key for it?", text: `${title} keeps running. When the repository is private, no new versions come from there any more.`, yes: "Forget it", bad: true, does: () => carry(() => send("delete", "/v0/git-access", { query: { url: url! } })) });
  const deeds = $derived<Deed[]>([
    ...(a.adapted ? [] : [{ label: url ? "Take it from another repository" : "Take it from a repository", icon: RepoIcon, does: change }]),
    ...(url ? [{ label: "Look whether it can be read", icon: KeyIcon, does: renew }, { label: "Forget its token or key", icon: ForgetIcon, bad: true, does: forget }] : []),
  ]);
  const field = { autocomplete: "off", autocapitalize: "none", spellcheck: false, class: "pointer-coarse:h-9" } as const;
</script>

{#snippet only()}<RepoFields {repo} />{/snippet}
{#snippet whole()}
  <Fact label="Repository">{#snippet control()}<Input aria-label="Repository" placeholder="https://" bind:value={() => repo.url, (v) => (repo.url = linkOf(v))} maxlength={2000} {...field} />{/snippet}</Fact>
  <RepoFields {repo} />
  <Fact label="Follows">{#snippet control()}<Pick label="Follows" value={follow} options={[{ value: "releases", label: "Each new release" }, { value: "commits", label: "Every change", hint: "The newest state of a branch, finished or not." }]} onpick={(v) => void (follow = v)} />{/snippet}</Fact>
  {#if follow === "commits"}<Fact label="Branch">{#snippet control()}<Input aria-label="Branch" placeholder="The usual one" bind:value={branch} maxlength={200} {...field} />{/snippet}</Fact>{/if}
  {#if !a.owner}<Fact label="Later versions">{#snippet control()}<Pick label="Later versions" value={apply} options={[{ value: "wait", label: "Wait for a yes" }, { value: "apply", label: "Come by themselves" }]} onpick={(v) => void (apply = v)} />{/snippet}</Fact>{/if}
{/snippet}

{#if says || sets}
  <Fact label="Comes from">
    {#snippet control()}
      <span class="min-w-0 flex-1 py-1.5 wrap-anywhere">{says || "Not known"}</span>
      {#if sets && deeds.length}<span class="-mr-1"><More {deeds} icon={DotsIcon} label="Where it comes from" /></span>{/if}
    {/snippet}
  </Fact>
{/if}
