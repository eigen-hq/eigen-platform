// An answer's blocks as cards (E-560, the design's blocksHTML): blocks of
// one area of the console share a card under one head that opens the area;
// on the area's own page the head goes, and so do the blocks that page
// shows anyway. Pure, so the grouping is tested.
import type { components } from "./api/schema";

export type Block = NonNullable<components["schemas"]["TaskAnswer"]["blocks"]>[number];

/** The console page a block belongs to; "" for none (a guide section). */
export function pageOf(b: Block): string {
  switch (b.component) {
    case "UsageChart":
      return b.read?.operation === "nodeUsage" ? "/machines" : "/apps";
    case "AppState":
    case "Containers":
    case "LogExcerpt":
    case "Events":
    case "App":
      return "/apps";
    case "Update":
      return "/updates";
    case "Person":
    case "Password":
    case "People":
    case "Access":
      return "/team";
    case "Restore":
    case "Copies":
      return "/backups";
    case "Database":
    case "Databases":
      return "/databases";
    case "Storage":
      return "/storage";
    case "Address":
      return "/addresses";
    case "Budget":
      return "/ai";
    case "Change":
    case "Changes":
      return "/changes";
    case "Proof":
      return "/evidence";
    case "MailServer":
      return "/mail";
    case "Guide":
      return "";
  }
}

/** The blocks an area's own page shows already: left out there. */
const ONPAGE = new Set<Block["component"]>(["Storage", "Databases"]);

/** Evidence names a step; a thing of the cell its subject. */
export const isEvidence = (b: Block) => !!b.step;

export type Card = { page: string; blocks: Block[] };

/** The blocks in cards, in the agent's order: blocks of one area that follow each other share one. here is the section the person is on. */
export function cards(blocks: Block[], here = ""): Card[] {
  const out: Card[] = [];
  for (const b of blocks) {
    const page = pageOf(b);
    if (page && page === here && ONPAGE.has(b.component)) continue;
    const last = out.at(-1);
    if (last && page && last.page === page) last.blocks.push(b);
    else out.push({ page, blocks: [b] });
  }
  return out;
}
