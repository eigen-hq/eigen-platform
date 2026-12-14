// What every area page gets from the router (E-552).
import type { components } from "../lib/api/schema";
import type { Caller } from "../lib/api/client";
import type { Role } from "../shell/nav";

export type PageProps = {
  role: Role;
  admin: boolean;
  /** The cell's domain, such as example.com. */
  cell: string;
  me: Caller;
  /** The rest of the path: /apps/wiki opens the app wiki. */
  open?: string;
  onnavigate: (href: string) => void;
  /** Where a hosted cell's plan is managed (E-473); absent elsewhere. */
  plan?: components["schemas"]["Hosting"]["plan"];
};
