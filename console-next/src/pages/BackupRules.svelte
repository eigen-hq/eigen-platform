<script lang="ts">
  // How long backups are kept, for every app.
  import { read } from "$lib/api/read.svelte";
  import { carry, make, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import { many } from "$lib/words";
  import Halves from "../parts/Halves.svelte";
  import Page from "../parts/Page.svelte";
  import Part from "../parts/Part.svelte";
  import Pick from "../parts/Pick.svelte";
  import Rule from "../parts/Rule.svelte";
  import { ask } from "../shell/asked.svelte";

  const me = read("/v0/whoami"), kept = read("/v0/backup-settings");
  const may = $derived(admin(me.value));
  /** With the one that holds now among them, wherever it was set. */
  const among = (all: number[], now: number, one: string) => [...new Set([...all, now])].sort((a, b) => a - b).map((n) => ({ value: String(n), label: many(n, one) }));
  function set(at: HTMLElement, next: { retentionDays?: number; keepCopies?: number }) {
    const now = kept.value!, to = { ...now, ...next };
    const put = () => send("put", "/v0/backup-settings", { body: to });
    if (to.retentionDays >= now.retentionDays && to.keepCopies >= now.keepCopies) return make(put);
    ask(at, {
      title: to.retentionDays < now.retentionDays ? `Keep backups for ${many(to.retentionDays, "day")} only?` : `Keep only the newest ${many(to.keepCopies, "backup")} for sure?`,
      text: to.retentionDays < now.retentionDays ? "Older ones are deleted for good, and no app can go back further. The ones you keep for good stay." : "Older ones are deleted for good once their time is over.",
      yes: "Keep fewer",
      bad: true,
      does: () => carry(put),
    });
  }
</script>

<Page of={[me, kept]}>
  {#if kept.value}
    {@const k = kept.value}
    <Halves>
      <Part title="How long backups stay">
        <Rule title="Every backup stays for" text="So long an app can go back to any of its days.">
          {#if may}<Pick label="Every backup stays for" value={String(k.retentionDays)} options={among([7, 14, 30, 60, 90, 180, 365], k.retentionDays, "day")} onpick={(v, at) => set(at, { retentionDays: Number(v) })} />{:else}<p class="py-1.5">{many(k.retentionDays, "day")}</p>{/if}
        </Rule>
        <Rule title="Each app's newest ones stay anyway" text="However old they are, so an app nobody backs up any more can still come back.">
          {#if may}<Pick label="Each app's newest ones stay anyway" value={String(k.keepCopies)} options={among([1, 3, 5, 10, 20], k.keepCopies, "backup")} onpick={(v, at) => set(at, { keepCopies: Number(v) })} />{:else}<p class="py-1.5">{many(k.keepCopies, "backup")}</p>{/if}
        </Rule>
      </Part>
    </Halves>
  {/if}
</Page>
