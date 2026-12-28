import { mount } from "svelte";
import "./app.css";
import Door from "./shell/Door.svelte";

// Going back in the browser shows a page as it was left, also after a sign-out: it asks anew who is here.
addEventListener("pageshow", (e) => e.persisted && location.reload());

mount(Door, { target: document.getElementById("app")! });
