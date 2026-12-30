// The apps' logos of @cell/ui in two parts, made by vite.config.ts.
declare module "virtual:app-marks" {
  export const files: [slug: string, url: string][];
  export const own: [slug: string, mark: { path: string; hex: string; title: string }][];
  export const others: Record<string, { hex: string; title: string }>;
}
declare module "virtual:app-marks/drawn" {
  export const drawn: [slug: string, path: string][];
}
