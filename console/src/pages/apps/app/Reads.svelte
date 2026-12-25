<script lang="ts">
  // An app the platform reads itself, whatever app it is (E-920): the offer
  // while it is off, with who finds what then, and once it is on what the
  // app is made of, each part of which an admin can keep out.
  import type { components } from "../../../lib/api/schema";
  import { andList } from "../../../lib/deploy";
  import { groupNames } from "../../../lib/groupname";
  import { plural } from "../../../lib/text";
  import Row from "../../../ds/page/Row.svelte";

  type App = components["schemas"]["App"];
  type Place = components["schemas"]["AppPlace"];
  let {
    app,
    asked,
    onswitch,
    onleave,
    onaccess,
  }: {
    app: App;
    /** A change of this is on its way. */
    asked: boolean;
    onswitch: (on: boolean) => Promise<void>;
    onleave: (out: string[], what: string) => Promise<void>;
    /** Opens who may use the app. */
    onaccess: () => void;
  } = $props();

  const title = $derived(app.title || app.name);
  const k = $derived(app.knowledge!);
  const groups = $derived(groupNames(app.groups));
  const them = $derived(app.open ? "everyone who works here" : groups.length ? andList(groups) : "everyone in your company");
  // While its setup is open only admins get in, and find it (E-971).
  const who = $derived(app.firstSignIn.pending ? `Right now that is only admins. Once its setup is done, it is ${them}` : `Right now that is ${them}`);
  const n = (x: number) => x.toLocaleString("en");

  let busy = $state(false);
  async function run(what: () => Promise<void>) {
    busy = true;
    try {
      await what();
    } finally {
      busy = false;
    }
  }

  const FEW = 5;
  let all = $state(false);
  const out = $derived(new Set(k.leaveOut ?? []));
  const places = $derived((k.places ?? []).filter((p) => !p.skipped).sort((a, b) => b.read - a.read));
  const names = $derived((k.places ?? []).filter((p) => p.skipped === "names").length);
  const left = $derived([...out].map((o) => ({ name: o, title: (k.places ?? []).find((p) => p.name === o)?.title ?? `The folder ${o.split("/").slice(1).join("/") || o}` })));
  const shown = $derived(all || places.length === FEW + 1 ? places : places.slice(0, FEW));
  const says = (p: Place) => {
    const what = `${n(p.found)} ${p.kind === "files" ? (p.found === 1 ? "file" : "files") : p.found === 1 ? "entry" : "entries"}`;
    return p.read < p.found ? `The newest ${n(p.read)} of ${what}. Your assistants look up the rest.` : what;
  };
  const leave = (o: string, what: string) => run(() => onleave([...out, o], `${what} stays out`));
  const bring = (o: string, what: string) => run(() => onleave([...out].filter((x) => x !== o), `${what} comes in`));
</script>

{#if k.off}
  <div class="ax-card">
    <Row icon="spark" title="People ask, instead of searching {title}" note="The search, your assistants and the agents then know what is in it: what was agreed, who is on it, what is due." />
    <Row icon="team" title={k.shared ? `Whoever may open ${title} finds what everyone sees there` : `Whoever may open ${title} finds all of it`} note={k.shared ? `${who}. What someone keeps to themselves in ${title} stays out, also when it becomes private later.` : `Also what someone keeps private in there, such as own notes or a board for two. ${who}.`}>
      {#snippet trail()}<button class="b" onclick={onaccess}>Change who</button>{/snippet}
    </Row>
    <Row icon="shield" title="It is only read" note="Nothing in {title} changes, and passwords and keys stay where they are. Turned off again, all of it leaves Knowledge within a minute." />
  </div>
  <div class="ax-acts go">
    {#if asked}<small>This is being changed.</small>
    {:else}<button class="b p" disabled={busy} onclick={() => run(() => onswitch(true))}>Bring it into Knowledge</button>{/if}
  </div>
{:else if places.length || left.length}
  <h3 class="ax-h">What is read</h3>
  {#if k.shared}<p class="only">Only what everyone in {title} sees. What someone keeps to themselves there stays out.</p>{/if}
  <div class="ax-card">
    {#each shown as p (p.name)}
      <Row icon={p.kind === "files" ? "files" : "db"} title={p.title} note={says(p)}>
        {#snippet trail()}{#if !asked}<button class="b" disabled={busy} aria-label="Keep {p.title} out" onclick={() => leave(p.name, p.title)}>Keep out</button>{/if}{/snippet}
      </Row>
    {/each}
    {#each left as o (o.name)}
      <Row icon="eye" title={o.title} note="Stays out, nobody finds it" off>
        {#snippet trail()}{#if !asked}<button class="b" disabled={busy} aria-label="Bring {o.title} in" onclick={() => bring(o.name, o.title)}>Bring in</button>{/if}{/snippet}
      </Row>
    {/each}
  </div>
  <div class="ax-acts go">
    {#if places.length > FEW + 1 && !all}<button class="lk" onclick={() => (all = true)}>{plural(places.length - FEW, "more part")} ›</button>{/if}
    {#if names}<small>{plural(names, "more list")} only {names === 1 ? "holds" : "hold"} names and settings: they help to read the rest.</small>{/if}
  </div>
{/if}

<style>
  .only {
    margin: 0 0 var(--s3);
    color: var(--mute);
  }
  .go {
    margin-top: var(--s3);
  }
</style>
