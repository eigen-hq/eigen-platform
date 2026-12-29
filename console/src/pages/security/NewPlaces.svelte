<script lang="ts">
  // Places on the internet an app never reached before (E-512): the app,
  // the line it drew, and the place. An admin says it is expected.
  import { api, must } from "../../lib/api/client";
  import { hostLogo, places, type BApp, type Boundary } from "../../lib/boundary";
  import { mark, type Mark } from "../../lib/logos";
  import { failureAsk } from "../../lib/task";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import { say } from "@cell/ui/keyboard";
  import Icon from "@cell/ui/Icon.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Chain from "../../ds/viz/Chain.svelte";

  let { b, appMark, onchanged, onlook }: { b: Boundary; appMark: (name: string) => Mark | undefined; onchanged: () => unknown; /** Opens the place, or the app when it reached several. */ onlook: (id: string) => void } = $props();

  // What a new outside place waits for, by app: an admin says it is expected.
  let marked = $state<Record<string, number>>({});
  let tried = $state<Record<string, unknown>>({});
  let busy = $state("");
  const fresh = $derived(places(b).apps.map((a) => ({ a, hosts: a.hosts.filter((h) => h.new).map((h) => h.host) })).filter((x) => x.hosts.length && !marked[x.a.name]));
  const answered = $derived(places(b).apps.filter((a) => marked[a.name]));
  async function expect(a: BApp, hosts: string[]) {
    busy = a.name;
    delete tried[a.name];
    try {
      must(await api.PUT("/v0/apps/{name}/expected-hosts", { params: { path: { name: a.name } }, body: { hosts: [...a.expected, ...hosts] } }));
      marked[a.name] = hosts.length;
      say("I will not ask again.");
      onchanged();
    } catch (e) {
      tried[a.name] = e;
    } finally {
      busy = "";
    }
  }
</script>

{#snippet logo(name: string, title: string)}<AppIcon {title} mark={appMark(name)} size={32} />{/snippet}

{#if fresh.length || answered.length}
  <Need>
    {#each answered as a (a.name)}
      <Row title={a.title} note="I will not ask again.">{#snippet lead()}{@render logo(a.name, a.title)}{/snippet}{#snippet trail()}<Ok text="expected" />{/snippet}</Row>
    {/each}
    {#each fresh as { a, hosts } (a.name)}
      {@const m = mark(hostLogo(hosts[0]!))}
      <div class="way" role="group" aria-label="{a.title}: {hosts[0]}">
        {@render logo(a.name, a.title)}
        <span class="ln"><Chain links={["warn"]} gap={2} /></span>
        <span class="to">{#if m}<AppIcon title={hosts[0]!} mark={m} size={18} />{:else}<Icon name="globe" size={18} />{/if}</span>
        <span class="nm"><b>{hosts[0]}</b><small>{hosts.length > 1 ? `and ${hosts.length - 1} more, ` : ""}new for {a.title}</small></span>
        <span class="acts">
          <button class="b p" disabled={busy === a.name} onclick={() => expect(a, hosts)}>It's expected</button>
          <button class="b" onclick={() => onlook(hosts.length === 1 ? `out:host:${hosts[0]}` : `app:${a.name}`)}>Look</button>
          {#if ask.can}<button class="b" onclick={() => ask.open(failureAsk([`The app ${a.name} looked up ${hosts.length === 1 ? "a place" : "places"} on the internet it never reached before:`], hosts.join("\n"), "Why does it reach them, and is that expected for this app?"), `the app ${a.name}, Network`, true)}>Ask</button>{/if}
        </span>
      </div>
      {#if tried[a.name]}<Failure error={tried[a.name]} doing="marking new places expected for {a.title}" onretry={() => expect(a, hosts)} />{/if}
    {/each}
  </Need>
{/if}

<style>
  /* An app, the line to a place it never reached, and the place. */
  .way {
    display: grid;
    grid-template-columns: 32px 72px 32px minmax(0, 1fr) auto;
    align-items: center;
    gap: 6px;
    padding: 10px 0;
  }
  .way + .way {
    border-top: 1px solid var(--line);
  }
  .ln {
    position: relative;
    height: 28px;
  }
  .to {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: color-mix(in oklab, var(--warn) 18%, var(--bg-page));
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--warn) 60%, transparent), 0 0 18px color-mix(in oklch, var(--warn) 32%, transparent);
  }
  .way .nm {
    display: grid;
    padding-left: 6px;
    font-size: var(--t-sm);
  }
  .way .nm b {
    overflow-wrap: anywhere;
  }
  .way small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  @container sec (max-width: 640px) {
    .way {
      grid-template-columns: 32px 40px 32px minmax(0, 1fr);
    }
    .way .acts {
      grid-column: 1 / -1;
      margin-top: 6px;
    }
  }
</style>
