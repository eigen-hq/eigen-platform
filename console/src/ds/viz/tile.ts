// The color a solid part has when an app is on it: the ground its logo stands on.
import { hueOf } from "../../lib/appcolor.svelte";
import type { Mark } from "../../lib/logos";

export const groundOf = (title: string, m?: Mark) => (!m ? `var(--app-${hueOf(title)})` : "url" in m ? "var(--white)" : `#${m.hex}`);
