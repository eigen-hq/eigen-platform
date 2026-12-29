// The apps an empty page shows as examples of what one can pick. Each is in
// the catalog, under this name and title: TestConsoleExamples holds them together, so no
// page promises an app nobody finds there.
export type FirstApp = { name: string; title: string; logo: string };

const VAULTWARDEN: FirstApp = { name: "vaultwarden", title: "Vaultwarden", logo: "vaultwarden" };
const PAPERLESS: FirstApp = { name: "paperless", title: "Paperless-ngx", logo: "paperless-ngx" };
const NEXTCLOUD: FirstApp = { name: "nextcloud", title: "Nextcloud", logo: "nextcloud" };
const ERPNEXT: FirstApp = { name: "erpnext", title: "ERPNext", logo: "erpnext" };

export const FIRST_APPS = [VAULTWARDEN, PAPERLESS, NEXTCLOUD];
/** Those that keep records in a database. */
export const RECORD_APPS = [ERPNEXT, PAPERLESS, NEXTCLOUD];
