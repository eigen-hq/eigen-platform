<script lang="ts">
  // How people get to an app (E-578): its address in the browser, on the
  // phone, on a computer; from where it opens and who the door lets in.
  import { plural } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import Code from "../../../ds/viz/Code.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const phone = $derived(app.downloads.filter((d) => d.platform !== "desktop"));
  const desk = $derived(app.downloads.filter((d) => d.platform === "desktop"));
  const ruled = $derived(!!s.rules?.rules?.some((r) => r.direction !== "out" && (r.effect === "deny" || (!r.path && (r.effect === "allow" || r.effect === "signIn")))));
  const from = $derived(ruled ? "where your rules let people in" : app.owner ? "from anywhere" : ({ anyone: "from anywhere", signedIn: "from anywhere, once signed in", network: "only from your company's network" } as Record<string, string>)[app.reach] ?? "from anywhere");
  const caption = $derived(
    !app.url
      ? app.ports.length
        ? `People and devices reach it on ${plural(app.ports.length, "port")} of its own.`
        : s.block
          ? "It is a database: only other apps of the cell reach it."
          : "Nobody opens it in a browser; it works for the other apps."
      : app.cutOff
        ? "While it is cut off, the address opens for nobody."
        : `Opens ${from}, encrypted${app.open ? ", without an account" : ", with your account"}.`,
  );
  const date = (iso: string) => new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "long" });
  const rules = $derived(s.rules?.rules?.length ?? s.bound?.rules ?? 0);
</script>

<Section icon="globe" title="How you get there" statement={s.host || "No web address"} {caption}>
  {#snippet link()}{#if app.url || app.ports.length || (s.admin && !s.block && !app.owner)}<button class="lk" onclick={() => s.show("address")}>Addresses ›</button>{/if}{/snippet}
  {#if app.url}
    <div class="ds">
      <div class="d">
        <Icon name="globe" size={20} /><span><b>In the browser</b><small>{s.host}</small></span>
        <button class="lk" onclick={() => s.copy(app.url!)}>{s.copied === app.url ? "Copied" : "Copy the address"}</button>
      </div>
      <button type="button" class="d kb" onclick={() => s.show("devices")}>
        <Icon name="phone" size={20} /><span><b>On the phone</b><small>{phone.length ? `Get the app "${phone[0]!.name}", give it this address, sign in.` : "Scan the code with the camera and sign in."}</small></span>
        <Code text={app.url} size={76} />
      </button>
      {#if desk.length || app.clients.length}
        <button type="button" class="d kb" onclick={() => s.show("devices")}>
          <Icon name="desktop" size={20} /><span><b>On a computer</b><small>{desk.length ? `With the app "${desk[0]!.name}".` : "With an app of its own, signed in with your account."}</small></span><span class="lk">Set up ›</span>
        </button>
      {/if}
    </div>
  {/if}
  {#if s.attack}
    <Row icon="shield" title="Under attack: every browser is checked" note="Since {ago(s.attack.since)}, by itself over {new Date(s.attack.until).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })}">{#snippet trail()}<button class="b" onclick={() => s.show("door")}>See it</button>{/snippet}</Row>
  {:else if s.sees && s.ruled && (app.url || app.ports.length)}
    <Row icon="lock" title="Who gets in, and from where" note={rules ? `${plural(rules, "rule")} of yours at the door` : `Opens ${from}; no finer rules`}>{#snippet trail()}<button class="lk" onclick={() => s.show("door")}>The door ›</button>{/snippet}</Row>
  {/if}
  {#if s.certWait}
    <Row icon="lock" title="Certificate" note={s.certWait === "being issued" ? "On its way, usually within a minute" : s.certWait} />
  {:else if s.cert?.notAfter}
    <Row icon="lock" title="Certificate" note="Valid until {date(s.cert.notAfter)}, {s.cert.late ? 'and late to renew' : 'renews by itself'}">
      {#snippet trail()}{#if s.cert!.late}<span class="cap2 badc">late</span>{:else}<span class="okm"><Icon name="check" size={14} />valid</span>{/if}{/snippet}
    </Row>
  {/if}
  {#if !app.url && app.ports.length}<Row icon="net" title={plural(app.ports.length, "port")} note={app.ports.map((p) => p.name).join(", ")}>{#snippet trail()}<button class="lk" onclick={() => s.show("address")}>See ›</button>{/snippet}</Row>{/if}
</Section>

<style>
  .ds {
    display: grid;
    gap: 6px;
    margin-bottom: 8px;
  }
  .d {
    display: grid;
    grid-template-columns: 20px minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    min-width: 0;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  .d.kb:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .d > span:not(.lk) {
    display: grid;
    min-width: 0;
  }
  .d b {
    font-size: var(--t-sm);
    line-height: 1.35;
  }
  .d small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  .d .lk {
    font-size: var(--t-sm);
  }
  .badc {
    color: var(--bad);
  }
  @container sec (max-width: 300px) {
    .d {
      grid-template-columns: 20px minmax(0, 1fr);
    }
    .d > .lk,
    .d > :global(.qr) {
      grid-column: 2;
      justify-self: start;
    }
  }
</style>
