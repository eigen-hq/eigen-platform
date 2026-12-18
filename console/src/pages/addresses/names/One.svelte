<script lang="ts">
  // One address: its way from the browser to the app, who may come in, its
  // certificate and its other names.
  import { waiting, type Address, type Cert } from "../../../lib/addressview";
  import { Doing } from "../../../lib/doing.svelte";
  import { logoKeys, mark } from "../../../lib/logos";
  import { day } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { ask } from "../../../shell/ask.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";
  import Sheet from "../../../ds/Sheet.svelte";
  import Ok from "../../../ds/page/Ok.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import Way from "./Way.svelte";
  import "../../../ds/page/sheet.css";

  let { a, cert, zone, mailEnds, onname, onclose }: { a: Address; cert?: Cert; zone: { icon: IconName; word: string }; /** Until when the mail server's certificate is valid. */ mailEnds?: string; onname?: () => void; onclose: () => void } = $props();
  const w = $derived(waiting(a)[0]);
  const all = $derived([...(a.own ? [a.own] : []), ...a.aliases]);
  const ends = $derived(cert?.notAfter ?? (a.app ? undefined : mailEnds));
  const tech = $derived([
    ...all.flatMap((d): [string, string][] => [...(d.message && d.state !== "Live" ? [[d.name, d.message] as [string, string]] : []), ...(d.detail ? [[`${d.name}: certificate`, d.detail] as [string, string]] : []), ...(d.record && d.state === "Waiting" ? [[`${d.record.type} ${d.record.name}`, d.record.value] as [string, string]] : [])]),
    ...(cert?.why ? [["Why not renewed", cert.why] as [string, string]] : []),
    ...(a.app?.runningVersion ? [["Version", a.app.runningVersion] as [string, string]] : []),
  ]);
  const doing = new Doing();
  let copied = $state("");
  const copy = (v: string) =>
    doing.act("copy", async () => {
      await navigator.clipboard.writeText(v);
      copied = v;
      setTimeout(() => (copied = ""), 1600);
      return "";
    });
</script>

<Sheet title={a.host} icon={a.app ? "globe" : "mail"} page={a.app ? `/apps/${encodeURIComponent(a.app.name)}` : "/mail"} wide {onclose}>
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">{a.what}</span>
      <span class="ap-z"><span class="zs {w || cert?.late ? 'warn' : ''}"><i></i>{w ? "A name is not reachable yet" : "Reachable"}</span><span>{zone.word}</span></span>
    </div>
    {#if a.url}<span class="ap-a"><a class="b p" href={a.url} target="_blank" rel="noreferrer">Open<Icon name="go" size={12} /></a></span>{/if}
  </div>
  <div class="dsec in"><Way {a} {cert} small /></div>
  <div class="pcard">
    <Row icon={zone.icon} title="Reached" note="{zone.word}, encrypted">
      {#snippet trail()}{#if a.app}<a class="lk" href="/apps/{encodeURIComponent(a.app.name)}">Change ›</a>{/if}{/snippet}
    </Row>
    <Row icon={cert?.late ? "warn" : "lock"} title="Certificate" note={cert?.late ? `should have renewed${ends ? `, ends ${day(ends)}` : ""}` : ends ? `valid until ${day(ends)}, renews itself` : a.app ? "renews itself" : "mail apps connect encrypted"}>
      {#snippet trail()}{#if cert?.late && ask.can}<button class="lk" onclick={() => ask.open(`The certificate of ${a.host} did not renew: `, "Addresses")}>Fix with me</button>{:else if ends && !cert?.late}<Ok text="valid" />{/if}{/snippet}
    </Row>
    {#each all as d (d.name)}
      {@const r = d.record}
      <Row icon="globe" title={d.name} note={d.state === "Live" ? (d === a.own ? "your own name, leads here" : "forwards to the address above") : d.state === "Issuing" ? "its certificate is on its way" : "waits for its DNS record"}>
        {#snippet trail()}{#if d.state === "Live"}<Ok text="live" />{:else if r}<button class="b" onclick={() => copy(`${r.type} ${r.name} ${r.value}`)}><Icon name="copy" size={14} />{copied ? "Copied" : "Copy the record"}</button>{/if}{/snippet}
      </Row>
    {/each}
    {#if a.app}
      {#if onname}<Row icon="plus" title="Another name" note="one of your own domain, that leads here too">{#snippet trail()}<button class="b" onclick={onname}>Add</button>{/snippet}</Row>{/if}
      <Row title="Points to" note={a.what}>
        {#snippet lead()}<AppIcon title={a.what} mark={mark(logoKeys(a.app!))} size={32} />{/snippet}
        {#snippet trail()}<a class="lk" href="/apps/{encodeURIComponent(a.app!.name)}">App ›</a>{/snippet}
      </Row>
    {:else}
      <Row icon="mail" title="Mailboxes" note="mail apps send and read here">
        {#snippet trail()}<a class="lk" href="/mail">Mail ›</a>{/snippet}
      </Row>
    {/if}
  </div>
  {#if doing.tried.copy}<Failure error={doing.tried.copy.error} onretry={doing.tried.copy.again} />{/if}
  {#if tech.length}<Tech cells={tech} />{/if}
</Sheet>

<style>
  .in {
    margin: var(--s4) 0;
    padding: var(--s4) 0;
    background: none;
  }
</style>
