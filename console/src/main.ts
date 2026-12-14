import { mount } from "svelte";
import "@fontsource-variable/geist-mono";
import "./ds/global.css";
import "./ds/page/blocks.css";
import "./lib/ui/legacy.css";
// The person's look paints the root before the first frame.
import "./lib/theme/theme.svelte";
import App from "./App.svelte";

mount(App, { target: document.getElementById("app")! });
