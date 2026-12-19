<script lang="ts">
  // One address's way from the browser to its app, with the words and
  // pictures of this page.
  import { wayOf, type Address, type Cert, type Step } from "../../../lib/addressview";
  import { logoKeys, mark } from "../../../lib/logos";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";
  import AddressPath from "../../../ds/viz/AddressPath.svelte";

  let { a, cert, small = false }: { a: Address; cert?: Cert; small?: boolean } = $props();
  const way = $derived(wayOf(a, cert));
  const TITLE: Record<Step["key"], string> = { browser: "Browser", name: "Name", cert: "Certificate", door: "Door", app: "App" };
  const icon = (k: Step["key"]): IconName | undefined => (k === "browser" ? "desktop" : k === "name" ? "globe" : k === "cert" ? "lock" : k === "door" ? (["globe", "login", "lan"] as const)[a.zone] : undefined);
</script>

<AddressPath {small} label="The way of {way.host} from the browser to {a.what}" stops={way.steps.map((s) => ({ ...s, icon: icon(s.key), title: s.key === "app" ? a.what : TITLE[s.key], note: s.key === "app" ? (s.state === "ok" ? "opens" : "waits for it") : s.note }))}>
  {#snippet lead()}{#if a.app}<AppIcon title={a.what} mark={mark(logoKeys(a.app))} size={small ? 26 : 38} />{:else}<Icon name="mail" size={small ? 18 : 24} />{/if}{/snippet}
</AddressPath>
