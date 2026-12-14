<script lang="ts">
  // Today's mail as two bars (E-552, E-566): what came in, to the inboxes
  // and into Junk; what went out, delivered and what came back.
  let { sent, bounced, received, spam }: { sent: number; bounced: number; received?: number; spam?: number } = $props();
  const ok = $derived(Math.max(0, sent - bounced));
  const inbound = $derived(received === undefined ? undefined : received + (spam ?? 0));
  const most = $derived(Math.max(1, sent, inbound ?? 0));
</script>

<div class="mf" role="img" aria-label="{inbound !== undefined ? `${inbound} mails in today, ${spam ?? 0} of them spam. ` : ''}{sent} mails out today, {bounced} came back">
  {#if inbound !== undefined}
    <div class="mf-r">
      <span class="mf-l">In <b>{inbound}</b></span>
      <span class="mf-b" style:width="{Math.max(8, (inbound / most) * 100)}%">
        {#if inbound}<i class="mfa" style:flex={received}></i>{#if spam}<i class="mfp" style:flex={spam}></i>{/if}{:else}<i class="mfz"></i>{/if}
      </span>
    </div>
    <div class="mf-k"><span><i class="mfa"></i>{received} to the inboxes</span><span><i class={spam ? "mfp" : "mfz"}></i>{spam} into Junk as spam</span></div>
  {/if}
  <div class="mf-r">
    <span class="mf-l">Out <b>{sent}</b></span>
    <span class="mf-b" style:width="{Math.max(8, (sent / most) * 100)}%">
      {#if sent}<i class="mfa" style:flex={ok}></i>{#if bounced}<i class="mfs" style:flex={bounced}></i>{/if}{:else}<i class="mfz"></i>{/if}
    </span>
  </div>
  <div class="mf-k"><span><i class="mfa"></i>{ok} delivered</span><span><i class={bounced ? "mfs" : "mfz"}></i>{bounced} came back</span></div>
</div>

<style>
  .mf {
    display: grid;
    gap: 4px;
    margin-top: var(--s4);
  }
  .mf-r {
    display: grid;
    grid-template-columns: 58px minmax(0, 1fr);
    align-items: center;
    gap: 12px;
  }
  .mf-l {
    font-size: var(--t-cap);
    color: var(--mute);
    display: flex;
    align-items: baseline;
    gap: 6px;
  }
  .mf-l b {
    font-size: var(--t-lead);
    font-weight: 600;
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  .mf-b {
    display: flex;
    gap: 2px;
    height: 12px;
    border-radius: var(--r-xs);
    overflow: hidden;
  }
  .mf-b i,
  .mf-k i {
    background: var(--ink);
  }
  .mf-b i.mfs,
  .mf-k i.mfs {
    background: var(--bad);
  }
  .mf-b i.mfp,
  .mf-k i.mfp {
    background: color-mix(in oklch, var(--ink) 26%, transparent);
  }
  .mf-b i.mfz {
    flex: 1;
    background: var(--tint2);
  }
  .mf-k {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 16px;
    font-size: var(--t-cap);
    color: var(--mute);
    padding-left: 70px;
    margin-bottom: 4px;
  }
  .mf-k span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .mf-k i {
    width: 8px;
    height: 8px;
    border-radius: var(--r-2);
  }
  .mf-k i.mfz {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--line);
  }
</style>
