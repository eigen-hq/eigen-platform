// The page of one app: far more than the list needs, so it comes when an app
// is opened or pointed at (E-991).
import { Code } from "../../shell/code.svelte";

export const ONE_APP = new Code(() => import("./AppDetail.svelte"));
