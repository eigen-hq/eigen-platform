<script lang="ts">
  // This computer joins the company (E-623, E-830): download one file, open
  // it, and it shows up by itself. The person is signed in on this page, so
  // the file knows whose computer it is; it works for one computer and an
  // hour. What the company can then see and do stands before the download.
  // On anything that cannot join, the file is for another computer.
  import { api, must } from "../../lib/api/client";
  import { mark } from "../../lib/logos";
  import { clock24 } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Step from "../../ds/page/Step.svelte";
  import Kinds from "../../ds/page/Kinds.svelte";
  import { here, titleOf, type Code, type Device } from "./devices";
  import { toClipboard } from "../../lib/clipboard";

  let { code = $bindable(), joined, onclose, onshow, onwords }: { code: Code | null; /** The computer that came in with this code. */ joined?: Device; onclose: () => void; onshow: (id: string) => void; /** Everything it tells and does, word for word. */ onwords: () => void } = $props();

  const at = here(navigator.userAgent);
  let kind = $state(at.kind ?? "deb");
  let arch = $state(at.arch);
  const KINDS = [
    { v: "deb" as const, title: "Ubuntu, Debian", note: "And Linux Mint", logos: ["ubuntu"] },
    { v: "rpm" as const, title: "Fedora", note: "And Red Hat", logos: ["fedora"] },
  ];

  let failed = $state<unknown>(null);
  let busy = $state(false);
  let fetched = $state(false);
  let line = $state(false);
  const file = $derived(code?.packages.find((p) => p.kind === kind && p.arch === arch)?.url);
  async function begin(then: "file" | "line") {
    busy = true;
    failed = null;
    try {
      code ??= must(await api.POST("/v0/me/devices/codes"));
      if (then === "line") line = true;
      else {
        fetched = true;
        // The browser saves it; this page stays.
        const a = document.createElement("a");
        a.href = code.packages.find((p) => p.kind === kind && p.arch === arch)!.url;
        a.download = "";
        a.click();
      }
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  let copied = $state<"" | "yes" | "no">("");
  async function copy() {
    try {
      await toClipboard(code!.command);
      copied = "yes";
    } catch {
      copied = "no";
    }
    setTimeout(() => (copied = ""), 1600);
  }
  const under = $derived(!!code && (fetched || line));

  const DEAL: { icon: IconName; title: string; say: string }[] = [
    { icon: "wrench", title: "It does for you", say: "Installs the company's apps and the updates, knows the office Wi-Fi" },
    { icon: "shield", title: "The company may", say: "Close company apps on it while it is not safe. Lock or erase it when it is reported lost" },
    { icon: "eye", title: "Nobody sees", say: "Your files, websites, messages, own programs, or where you are" },
  ];
</script>

<Sheet title="Add a computer" icon="desktop" mid {onclose}>
  {#if at.other && !under && !joined}
    <p class="other"><Mascot mood="think" size={36} /><span>This is {at.other}, and only computers with Linux can join today. Open this page there, or get the file here and carry it over.</span></p>
  {/if}
  {#if !under && !joined}
    <ul class="deal">{#each DEAL as x (x.title)}<li><span><Icon name={x.icon} size={18} /></span><b>{x.title}</b><small>{x.say}</small></li>{/each}</ul>
    <button type="button" class="lk words" onclick={onwords}>All of it, word for word ›</button>
  {/if}
  <ol class="steps">
    <Step n={1} title={under || joined ? "The file is yours" : "Download the file"} state={under || joined ? "done" : "now"}>
      {#if !under && !joined}
        <Kinds label="What runs on the computer" options={KINDS} bind:value={kind} />
        <label class="arm"><input type="checkbox" checked={arch === "arm64"} onchange={(e) => (arch = e.currentTarget.checked ? "arm64" : "amd64")} />It has an ARM processor (rare)</label>
        <button class="b p" disabled={busy} onclick={() => begin("file")}><AppIcon title={kind === "deb" ? "Ubuntu" : "Fedora"} mark={mark([kind === "deb" ? "ubuntu" : "fedora"])} size={20} />{busy ? "One moment …" : "Download"}</button>
        {#if failed}<div class="tf"><Failure error={failed} doing="making the file" onretry={() => begin("file")} /></div>{/if}
      {/if}
    </Step>
    <Step n={2} title={line ? "Run this line in its terminal" : "Open it and press Install"} note={under && !joined ? (line ? "It asks for the computer's own password, then sets itself up." : "It is in Downloads, named cell-device. The computer asks for its own password.") : ""} state={joined ? "done" : under ? "now" : "later"}>
      {#if under && !joined}
        {#if line}<div class="code"><code>{code!.command}</code><button class="b" onclick={copy}><Icon name={copied === "yes" ? "check" : "copy"} />{copied === "yes" ? "Copied" : copied === "no" ? "Copy failed" : "Copy"}</button></div>
        {:else}<p class="alt"><a class="lk" href={file} download>Download it again</a><button type="button" class="lk" onclick={() => begin("line")}>Rather use a terminal</button></p>{/if}
      {/if}
    </Step>
    <Step n={3} title={joined ? `${titleOf(joined)} is here` : "It shows up here"} note={joined ? "The company's apps come by themselves now." : ""} state={joined || under ? "now" : "later"}>
      {#if joined}
        <div class="wait"><Mascot mood="happy" size={36} /><button class="b p" onclick={() => onshow(joined!.id)}>Show me</button><button class="b" onclick={onclose}>Done</button></div>
      {:else if under}
        <div class="wait"><Mascot mood="think" size={36} ring /><span><b class="agentv">I look out for it …</b><small>You can close this. The file is yours alone and works for one computer until {clock24(code!.expiresAt)}.</small></span></div>
      {/if}
    </Step>
  </ol>
</Sheet>

<style>
  .other {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 0 0 var(--s5);
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
  }
  .deal {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--s4);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .deal li {
    display: grid;
    align-content: start;
    gap: 4px;
  }
  .deal span {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    margin-bottom: 6px;
    border-radius: 50%;
    background: var(--bg-page);
  }
  .deal b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .deal small {
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  .words {
    margin: var(--s3) 0 var(--s6);
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-sm);
    color: var(--link);
    cursor: pointer;
  }
  .arm {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 10px 0 var(--s4);
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .alt {
    display: flex;
    flex-wrap: wrap;
    gap: 6px var(--s4);
    margin: 0;
  }
  .alt .lk {
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-sm);
    color: var(--link);
    cursor: pointer;
  }
  .b {
    gap: 8px;
  }
  .steps {
    margin: 0;
    padding: 0;
  }
  .wait {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .wait small {
    display: block;
    margin-top: 2px;
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  .code {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 8px;
  }
  .code code {
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-family: var(--font-mono);
    font-size: var(--t-cap);
    overflow-wrap: anywhere;
  }
  .tf {
    margin-top: var(--s3);
  }
  @media (max-width: 720px) {
    .deal {
      grid-template-columns: minmax(0, 1fr);
      gap: var(--s3);
    }
    .deal li {
      grid-template-columns: 36px minmax(0, 1fr);
      gap: 0 12px;
    }
    .deal span {
      grid-row: 1 / 3;
      margin: 0;
    }
  }
</style>
