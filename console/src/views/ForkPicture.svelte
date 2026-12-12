<script lang="ts">
  // The two sources of an adapted app as a picture (E-497): the project and
  // the company's copy come together, or do not, and what runs of it.
  import { hostName, joint, page, repo, type Adaptation } from "../lib/adapted";
  import { logoKeys, sourceMark } from "../lib/logos";
  import { plural } from "../lib/text";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Mark from "../lib/ui/Mark.svelte";

  let { a, app, title }: { a: Pick<Adaptation, "state" | "fit" | "project" | "copy" | "on" | "newest" | "behind" | "branch">; app: { name: string; spec?: unknown }; title: string } = $props();

  const j = $derived(joint(a));
  const project = $derived(repo(a.project));
  const mine = $derived(repo(a.copy?.url));
  const mark = $derived(sourceMark("git", page(a.copy?.url)));
  // Whether the app runs what the joint made.
  const runs = $derived(a.state === "current" || a.state === "pushed" ? "ok" : j.tone === "warn" ? "warn" : "wait");
  const newest = $derived(a.newest || a.fit?.version);
  const yours = $derived([a.fit?.commitCount ? plural(a.fit.commitCount, "commit") : "", a.fit?.fileCount ? `${plural(a.fit.fileCount, "file")} changed` : ""].filter(Boolean).join(", ") || (a.fit && a.fit.result !== "Unrelated" ? "no changes yet" : "your changes"));
</script>

<div class="pic {j.tone}" class:runs={runs === "ok"}>
  <div class="sources">
    <a class="node" href={page(a.project)} target="_blank" rel="noopener noreferrer">
      <Logo keys={[project.path.split("/").at(-1) ?? "", ...logoKeys(app)]} {title} size={34} />
      <span class="txt"><strong>The project</strong><small class="mono">{project.path}</small><small>{newest ? `${a.branch ? "commit" : "newest version"} ${newest}` : `on ${hostName(project.host)}`}</small></span>
    </a>
    <a class="node" href={page(a.copy?.url)} target="_blank" rel="noopener noreferrer">
      <span class="host" aria-hidden="true">{#if mark}<Mark {mark} size={18} />{:else}<Icon name="branch" size={17} stroke={2} />{/if}</span>
      <span class="txt"><strong>Your copy</strong><small class="mono">{mine.path}{a.copy?.ref ? ` @ ${a.copy.ref}` : ""}</small><small>{yours}</small></span>
    </a>
  </div>
  <div class="join">
    <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
      <path d="M0 25 C 60 25, 50 50, 100 50" vector-effect="non-scaling-stroke" class:far={j.tone !== "ok"} />
      <path d="M0 75 C 60 75, 50 50, 100 50" vector-effect="non-scaling-stroke" />
    </svg>
    <span class="dot"><Icon name={j.icon} size={15} stroke={2.4} /></span>
  </div>
  <div class="out {runs}"><small>{j.says}</small></div>
  <div class="node result">
    <Logo {app} {title} size={40} />
    <span class="txt"><strong>{title}</strong><small>{a.on ? `runs ${a.on}` : "runs"}</small><small>{a.on ? "with your changes" : "the original"}</small></span>
  </div>
</div>

<style>
  .pic {
    --tone: var(--color-ok);
    display: grid;
    grid-template-columns: minmax(200px, auto) minmax(60px, 1fr) minmax(110px, 1fr) auto;
    align-items: center;
    padding: 22px 24px;
  }
  .pic.warn {
    --tone: var(--color-warn);
  }
  .pic.wait {
    --tone: var(--color-line-strong);
  }
  .sources {
    display: grid;
    gap: 18px;
    min-width: 0;
  }
  .node {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
    min-height: 58px;
    color: var(--color-ink);
  }
  a.node:hover strong {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .host {
    display: grid;
    place-items: center;
    flex: none;
    width: 34px;
    height: 34px;
    border-radius: 11px;
    background: var(--color-tile);
  }
  .txt {
    display: grid;
    min-width: 0;
  }
  strong {
    font-size: 14px;
    font-weight: 600;
  }
  small {
    font-size: 12px;
    line-height: 1.4;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  small.mono {
    font-size: 11.5px;
    color: var(--color-muted);
  }
  .join {
    position: relative;
    align-self: stretch;
    margin: 0 14px 0 12px;
  }
  svg {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    overflow: visible;
  }
  path {
    fill: none;
    stroke: var(--tone);
    stroke-width: 2px;
  }
  /* The version that does not go in, or is not looked at yet. */
  .far {
    stroke-dasharray: 5 5;
  }
  .dot {
    position: absolute;
    right: -14px;
    top: 50%;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    margin-top: -14px;
    border-radius: 50%;
    background: var(--color-surface);
    border: 2px solid var(--tone);
    color: var(--tone);
  }
  .wait .dot {
    color: var(--color-text);
  }
  .out {
    display: grid;
    justify-items: center;
    align-content: end;
    height: 26px;
    margin: 0 14px 24px 2px;
    padding-bottom: 5px;
    border-bottom: 2px solid var(--tone);
  }
  .out.warn,
  .out.wait {
    border-bottom: 2px dashed var(--color-line-strong);
  }
  .out small {
    color: var(--color-ink);
    white-space: nowrap;
  }
  .pic.warn .out small {
    color: var(--color-warn-ink);
    font-weight: 500;
  }
  /* Narrow: the sources above, the joint below them, then what runs. */
  @media (max-width: 760px) {
    .pic {
      grid-template-columns: minmax(0, 1fr);
      padding: 18px;
    }
    .sources {
      gap: 10px;
    }
    .join {
      height: 40px;
      margin: 4px 0 0 17px;
      border-left: 2px solid var(--tone);
    }
    .join svg {
      display: none;
    }
    .dot {
      left: -15px;
      right: auto;
      top: auto;
      bottom: -14px;
    }
    .out {
      justify-items: start;
      align-content: start;
      height: 46px;
      margin: 0 0 4px 17px;
      padding: 0 0 0 24px;
      border-bottom: 0;
      border-left: 2px solid var(--tone);
    }
    .out small {
      margin-top: -8px;
    }
    .out.warn,
    .out.wait {
      border-bottom: 0;
      border-left: 2px dashed var(--color-line-strong);
    }
  }
</style>
