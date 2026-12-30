// What builds each solid picture of the pages. The painter's worker brings
// one once a page shows it (ds/viz/painter.ts).
export const kinds = {
  apps: () => import("./deploy/crates"),
  built: () => import("./apps/app/built"),
  copies: () => import("./backups/nights"),
  disk: () => import("./storage/drive"),
  drums: () => import("./storage/drums"),
  land: () => import("./start/land"),
  machine: () => import("./storage/board"),
  nights: () => import("./apps/app/pile"),
  room: () => import("./own/room"),
  shift: () => import("./backups/shift"),
  way: () => import("./elsewhere/way"),
};
export type Kind = keyof typeof kinds;
