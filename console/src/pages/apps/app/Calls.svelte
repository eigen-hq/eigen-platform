<script lang="ts">
  // How calls get into an app: its own call server with its ports, or the
  // relay of the cell for calls from browser to browser.
  import { mark } from "../../../lib/logos";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import CallPath from "../../../ds/viz/CallPath.svelte";
  import { first, type AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const sfu = $derived(app.sfu);
  const ports = $derived(app.ports.filter((x) => x.name === "sfu-tcp" || x.name === "sfu-udp"));
  const STATE = { open: "Open", wait: "Not yet" } as const;
</script>

{#if s.wantsCalls}
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">{s.title} has a call server of its own, which the cell runs, updates and repairs.</span>
      <span class="ap-z"><span class="zs {sfu?.ready ? 'ok' : 'wait'}"><i></i>{sfu?.ready ? "The call server answers" : "The call server starts"}</span>{#if sfu?.message || s.waitFor("call server")}<span>{first(sfu?.message || s.waitFor("call server"))}</span>{/if}</span>
    </div>
  </div>
  <div class="ax-pic">
    <CallPath
      label="How a call reaches {s.title}"
      callers={sfu?.reach === "Internet" ? "from anywhere" : sfu?.reach === "Router" ? "once the router forwards" : sfu?.reach === "Network" ? "in your network only" : sfu?.reach === "Cell" ? "none yet" : "browsers and phones"}
      through={{ text: sfu?.tcpPort ? `TCP ${sfu.tcpPort} · UDP ${sfu.udpPort}` : "media", ok: !!sfu?.ready && sfu.reach === "Internet" && ports.length === 2 && ports.every((x) => x.state === "Open") }}
      server={{ title: "Call server", note: `LiveKit · ${sfu?.ready ? "answers" : "starting"}`, mark: mark(["livekit"]), ready: !!sfu?.ready }}
      app={{ title: s.title, mark: s.mark }}
      to={sfu?.webhook ? "tokens · events" : "tokens"}
    />
  </div>
  <div class="ax-card">
    {#if sfu}<Row icon="net" title="Where browsers join" note="With a token {s.title} signs">{#snippet trail()}<button class="lk" onclick={() => s.copy(sfu!.url)}>{s.copied === sfu!.url ? "Copied" : "Copy"}</button>{/snippet}</Row>{/if}
    {#each ports as x (x.name)}
      <Row icon="net" title={x.name === "sfu-udp" ? "Audio and video, the fast way" : "For networks that let no UDP through"} note={x.state === "Open" ? `${x.name === "sfu-udp" ? "UDP" : "TCP"} ${(x.name === "sfu-udp" ? sfu?.udpPort : sfu?.tcpPort) ?? ""}, open` : x.message || x.state}>
        {#snippet trail()}<span class="zs {x.state === 'Open' ? 'ok' : 'wait'}"><i></i>{STATE[x.state === "Open" ? "open" : "wait"]}</span>{/snippet}
      </Row>
    {/each}
  </div>
  {#if sfu}
    <Tech cells={[["API", `http://cell-sfu.app-${app.name}.svc.cluster.local:7880` + ", inside the cell"], ["Key", `Secret cell-sfu in app-${app.name}, keys apiKey and apiSecret`], ["Events", sfu.webhook || "none: the manifest names no needs.sfu.webhookPath"], ...ports.map((x) => [x.name, `${x.address ?? ""}:${(x.name === "sfu-udp" ? sfu!.udpPort : sfu!.tcpPort) ?? ""}`] as [string, string]), ...(sfu.image ? [["Image", sfu.image] as [string, string]] : [])]} />
  {/if}
{/if}
{#if s.needs.turn === true}
  <h3 class="ax-h">Calls between browsers</h3>
  <p class="ax-says">{app.without.find((w) => w.need === "turn")?.message ?? (s.waitFor("turn") || "Relayed through the cell when people are on different networks")}</p>
{/if}
