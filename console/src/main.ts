import { mount } from "svelte";
import "@fontsource-variable/geist-mono";
import "@cell/ui/base.css";
import "./ds/global.css";
import "./ds/page/blocks.css";
// Every style that is not a component's own, here and in this order: pages
// load their styles as they open, and none may look different after another.
import "./ds/talk/talk.css";
import "./pages/apps/app.css";
import "./ds/page/sheet.css";
// The person's look paints the root before the first frame.
import "@cell/ui/theme";
import "./lib/names.svelte";
import App from "./App.svelte";

mount(App, { target: document.getElementById("app")! });
