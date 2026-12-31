// The matter of the knowledge cloud (E-584), drawn by the graphics card:
// the folded hull of the body, what each entry lights up around it, and the
// threads between entries. All are points, so the whole is one draw. A
// thought runs along a thread from one entry to the next and lights both;
// the canvas over it (KnowledgeSpace.svelte) draws logos and names.
import { BODY, type Cam, type KEdge, type KNode, type P3 } from "../../lib/kg3";
import { along, dice, shown, type Paint, type RGB } from "../motion";
import { standIn } from "./card";

const VERT = `
attribute vec3 a_pos; attribute vec3 a_col; attribute vec4 a_x; attribute vec3 a_fire;
uniform vec3 u_to; uniform vec4 u_turn; uniform vec4 u_view; uniform vec3 u_hand; uniform float u_t, u_dpr, u_form, u_calm, u_much, u_dark;
varying vec4 v_c; varying vec2 v_core;
void main() {
  vec3 p = a_pos; float t = u_t, seed = a_x.z;
  p = p * (1.0 + 0.016 * sin(t * 0.8) * u_much) + u_much * vec3(
    sin(a_pos.y * 0.013 + t * 0.42) * 7.0 + sin(a_pos.z * 0.019 - t * 0.31) * 5.0,
    sin(a_pos.z * 0.014 + t * 0.37 + 1.3) * 7.0 + sin(a_pos.x * 0.017 + t * 0.27) * 5.0,
    sin(a_pos.x * 0.011 - t * 0.33 + 2.1) * 7.0 + sin(a_pos.y * 0.018 + t * 0.29) * 4.0);
  // Each speck shivers a little on its own.
  p += u_much * 1.6 * vec3(sin(t * 1.9 + seed * 40.0), sin(t * 1.7 + seed * 71.0), sin(t * 2.1 + seed * 23.0));
  // It comes together out of dust.
  float f = clamp(u_form * 1.45 - seed * 0.45, 0.0, 1.0); f = 1.0 - pow(1.0 - f, 3.0);
  float a = (1.0 - f) * (1.6 + seed); vec3 d = vec3(p.x * cos(a) - p.z * sin(a), p.y, p.x * sin(a) + p.z * cos(a)) * (1.0 + (1.0 - f) * (0.9 + 2.2 * seed));
  vec3 q = d - u_to;
  q = vec3(q.x * u_turn.x - q.z * u_turn.y, q.y, q.x * u_turn.y + q.z * u_turn.x);
  q = vec3(q.x, q.y * u_turn.z - q.z * u_turn.w, q.y * u_turn.w + q.z * u_turn.z);
  float z = q.z + u_view.w;
  if (z < 30.0) { gl_Position = vec4(2.0, 2.0, 2.0, 1.0); gl_PointSize = 0.0; return; }
  float k = u_view.z / z;
  vec2 s = vec2(u_view.x * 0.5 + q.x * k, u_view.y * 0.5 + q.y * k);
  // The pointer stirs and lights what is near it.
  vec2 w = s - u_hand.xy; float r = length(w), near = u_hand.z * exp(-r * r / 9000.0);
  s += (vec2(-w.y, w.x) * 0.10 + w * 0.07) * near * step(a_x.w, 0.5);
  // A thought: on a thread it passes at its place, in an entry it flashes and fades.
  float age = t - a_fire.x, hot = 0.0;
  if (a_x.w > 0.5) { float at = a_x.w - 1.0; at = a_fire.y < 0.0 ? 1.0 - at : at; float x = age / 0.75 - at; hot = age > 0.0 ? (x > 0.0 ? exp(-x * 11.0) : exp(-x * x * 900.0)) * 1.15 : 0.0; }
  else if (a_x.w < -0.5 && age > 0.0) hot = exp(-age * 2.3) * a_fire.y * 0.75;
  float fog = clamp(1.55 - z / (u_view.w * 1.32), 0.10, 1.0);
  float shine = a_x.y * (0.8 + 0.2 * sin(t * 1.6 + seed * 60.0)) * fog * fog * mix(1.0, a_fire.z, u_calm) * (1.0 + near * 1.5) + hot * fog;
  shine *= f * (1.0 - 0.5 * (1.0 - f));
  vec3 c = mix(a_col, u_dark > 0.5 ? vec3(1.0) : a_col * 0.7, clamp(hot * 0.5 + near * 0.14, 0.0, 0.62));
  v_c = vec4(c, clamp(shine, 0.0, 1.0)); v_core = vec2(a_x.w < -0.5 ? 1.0 : 0.0, u_dark);
  gl_PointSize = clamp(a_x.x * k * (1.0 + hot * 0.45 + near * 0.3) * 1.55, 1.1, 60.0) * u_dpr;
  gl_Position = vec4(s.x / u_view.x * 2.0 - 1.0, 1.0 - s.y / u_view.y * 2.0, 0.0, 1.0);
}`;
const FRAG = `
precision mediump float; varying vec4 v_c; varying vec2 v_core;
void main() {
  float d = length(gl_PointCoord - 0.5) * 2.0; if (d > 1.0) discard;
  float a = pow(1.0 - d, 1.7) + (1.0 - smoothstep(0.16, 0.34, d)) * 0.75 * v_core.x; a = min(1.0, a) * v_c.a;
  gl_FragColor = vec4(v_c.rgb * a, v_core.y > 0.5 ? a * max(v_c.r, max(v_c.g, v_c.b)) : a);
}`;

const FLOATS = 10, MOVING = 3;
/** How the hull folds: near 0 is a furrow, where almost nothing is. */
const fold = (x: number, y: number, z: number) => Math.sin(6.4 * x + 2.3 * Math.sin(3.4 * y + 1.9 * z)) * Math.cos(5.6 * y + 2.2 * Math.sin(3.1 * z + 2.2 * x));
const bend = (p: P3, q: P3, seed: number, k: number): P3 => {
  // A thread hangs in an arc, pulled towards the middle of the body.
  const lift = Math.sin(Math.PI * k), far = Math.hypot(p.x - q.x, p.y - q.y, p.z - q.z) * 0.16;
  const at = (a: number, b: number, o: number) => (a + (b - a) * k) * (1 - 0.1 * lift) + Math.sin(seed * 9 + o) * far * lift;
  return { x: at(p.x, q.x, 0), y: at(p.y, q.y, 2), z: at(p.z, q.z, 4) };
};

export type Matter = { /** How fine it is drawn at most: where the processor stands in for a graphics card, each point costs it four times as much on a fine screen. */ most: number; draw(v: { w: number; h: number; dpr: number; t: number; cam: Cam; hand: [number, number, number]; form: number; calm: number; much: number; dark: boolean }): void; /** A thought lights an entry. */ flash(id: string, t: number, power: number): void; /** It runs along a thread, from one end to the other. */ pass(edge: number, from: string, t: number): void; /** What stays bright while the rest steps back. */ lit(ids: Set<string> | null): void; /** Frees what it holds, for another cloud on the same canvas. */ free(): void };

/** Builds the cloud; undefined where the browser has no graphics for it (the canvas over it then draws the threads). */
export function matter(el: HTMLCanvasElement, nodes: KNode[], edges: KEdge[], pos: Map<string, P3>, colorOf: (group: string) => RGB | undefined, c: Paint, much: number): Matter | undefined {
  const gl = el.getContext("webgl", { alpha: true, premultipliedAlpha: true, antialias: false, depth: false });
  if (!gl) return undefined;
  const R = dice(23), own = new Map<string, RGB>();
  for (const n of nodes) if (n.kind === "hub") own.set(n.group, shown(colorOf(n.group) ?? along(c.ramp, 0.5 + pos.get(n.id)!.x / BODY.x / 2), c.dark));
  const hubs = nodes.filter((n) => n.kind === "hub").map((n) => ({ p: pos.get(n.id)!, c: own.get(n.group)! }));
  const still: number[] = [], moving: number[] = [];
  const dot = (x: number, y: number, z: number, col: RGB, size: number, shine: number, role: number, light = 0) => {
    still.push(x, y, z, col[0] / 255, col[1] / 255, col[2] / 255, size, shine, R(), role);
    moving.push(-100, 0, light);
  };
  // The color at a place: the look's gradient along the body, tinted by the regions near it.
  const tint = (x: number, y: number, z: number): RGB => {
    const base = along(c.ramp, 0.5 + (x / BODY.x) * 0.46 + (y / BODY.y) * 0.12);
    let sum = 0.9, r = base[0] * 0.9, g = base[1] * 0.9, b = base[2] * 0.9;
    for (const h of hubs) {
      const w = 1.5 * Math.exp(-((x - h.p.x) ** 2 + (y - h.p.y) ** 2 + (z - h.p.z) ** 2) / 9500);
      (sum += w), (r += h.c[0] * w), (g += h.c[1] * w), (b += h.c[2] * w);
    }
    return shown([r / sum, g / sum, b / sum], c.dark);
  };
  // The hull: two halves with a cleft between them, folded; its furrows stay dark.
  const hull = Math.round(13500 * much), inner = Math.round(3600 * much), glow = c.dark ? 1 : 1.25;
  for (let i = 0, made = 0; made < hull && i < hull * 6; i++) {
    const u = R() * 2 - 1, a = R() * 6.2832, s = Math.sqrt(1 - u * u), x = Math.cos(a) * s, y = u, z = Math.sin(a) * s, f = Math.abs(fold(x, y, z));
    if (f < 0.2 && R() > 0.1) continue;
    const cleft = 1 - 0.2 * Math.exp(-((z / 0.11) ** 2)) * Math.max(0, 0.5 - y), low = y > 0.35 ? 1 - (y - 0.35) * 0.32 : 1, q = (0.95 + 0.085 * f) * cleft;
    dot(x * BODY.x * 1.07 * q, y * BODY.y * 1.07 * q * low, z * BODY.z * 1.07 * q, tint(x * BODY.x, y * BODY.y, z * BODY.z), 2.1 + R() * R() * 4.6, (0.17 + 0.42 * f * R()) * glow, 0);
    made++;
  }
  for (let i = 0; i < inner; i++) {
    const q = Math.cbrt(R()) * 0.92, u = R() * 2 - 1, a = R() * 6.2832, s = Math.sqrt(1 - u * u), [x, y, z] = [Math.cos(a) * s * q * BODY.x, u * q * BODY.y, Math.sin(a) * s * q * BODY.z];
    dot(x, y, z, tint(x, y, z), 1.8 + R() * 3, (0.08 + R() * 0.13) * glow, 0);
  }
  // Each entry a bright grain with its own haze.
  const spans = new Map<string, [number, number]>();
  for (const n of nodes) {
    const p = pos.get(n.id)!, from = moving.length / MOVING, col = own.get(n.group) ?? tint(p.x, p.y, p.z), hub = n.kind === "hub";
    if (!hub) dot(p.x, p.y, p.z, col, 15, 0.95, -1, 0.25);
    for (let i = 0, m = hub ? 46 : 9; i < m * Math.max(0.5, much); i++) {
      const q = (hub ? 34 : 12) * Math.cbrt(R()), u = R() * 2 - 1, a = R() * 6.2832, s = Math.sqrt(1 - u * u);
      dot(p.x + Math.cos(a) * s * q, p.y + u * q, p.z + Math.sin(a) * s * q, col, 2 + R() * 3.4, 0.2 + R() * 0.34, -1, 0.25);
    }
    spans.set(n.id, [from, moving.length / MOVING]);
  }
  // The threads: grains so close that they read as lines.
  const runs = edges.map((e): [number, number] => {
    const from = moving.length / MOVING, p = pos.get(e.a), q = pos.get(e.b);
    if (p && q) {
      const n = Math.max(6, Math.round((Math.hypot(p.x - q.x, p.y - q.y, p.z - q.z) / (e.kind === "cross" ? 3.4 : 4.4)) * Math.max(0.6, much))), seed = R() * 6, [x, y] = [own.get(nodes.find((m) => m.id === e.a)!.group)!, own.get(nodes.find((m) => m.id === e.b)!.group)!];
      for (let i = 1; i < n; i++) {
        const k = i / n, b = bend(p, q, seed, k);
        dot(b.x, b.y, b.z, [x[0] + (y[0] - x[0]) * k, x[1] + (y[1] - x[1]) * k, x[2] + (y[2] - x[2]) * k], e.kind === "cross" ? 2.8 : 2.2, e.kind === "cross" ? 0.62 : e.kind === "ref" ? 0.4 : 0.24, 1 + k, 0.2);
      }
    }
    return [from, moving.length / MOVING];
  });

  const part = (kind: number, text: string) => {
    const s = gl.createShader(kind)!;
    gl.shaderSource(s, text);
    gl.compileShader(s);
    if (!gl.getShaderParameter(s, gl.COMPILE_STATUS) && !gl.isContextLost()) throw new Error(`The knowledge cloud's shader: ${gl.getShaderInfoLog(s)}`);
    return s;
  };
  const prog = gl.createProgram()!;
  gl.attachShader(prog, part(gl.VERTEX_SHADER, VERT));
  gl.attachShader(prog, part(gl.FRAGMENT_SHADER, FRAG));
  gl.linkProgram(prog);
  if (!gl.getProgramParameter(prog, gl.LINK_STATUS) && !gl.isContextLost()) throw new Error(`The knowledge cloud's shader: ${gl.getProgramInfoLog(prog)}`);
  gl.useProgram(prog);
  const held: WebGLBuffer[] = [];
  const buf = (data: Float32Array<ArrayBuffer>, use: number) => {
    const b = gl.createBuffer()!;
    held.push(b);
    gl.bindBuffer(gl.ARRAY_BUFFER, b);
    gl.bufferData(gl.ARRAY_BUFFER, data, use);
    return b;
  };
  const attr = (name: string, size: number, stride: number, at: number) => {
    const l = gl.getAttribLocation(prog, name);
    gl.enableVertexAttribArray(l);
    gl.vertexAttribPointer(l, size, gl.FLOAT, false, stride * 4, at * 4);
  };
  buf(new Float32Array(still), gl.STATIC_DRAW);
  attr("a_pos", 3, FLOATS, 0);
  attr("a_col", 3, FLOATS, 3);
  attr("a_x", 4, FLOATS, 6);
  const live = new Float32Array(moving), fire = buf(live, gl.DYNAMIC_DRAW);
  attr("a_fire", 3, MOVING, 0);
  const uni = (n: string) => gl.getUniformLocation(prog, n);
  const U = { to: uni("u_to"), turn: uni("u_turn"), view: uni("u_view"), hand: uni("u_hand"), t: uni("u_t"), dpr: uni("u_dpr"), form: uni("u_form"), calm: uni("u_calm"), much: uni("u_much"), dark: uni("u_dark") };
  const count = live.length / MOVING;
  gl.enable(gl.BLEND);

  function send([a, b]: [number, number], set: (i: number) => void) {
    if (a === b) return;
    for (let i = a; i < b; i++) set(i * MOVING);
    gl!.bindBuffer(gl!.ARRAY_BUFFER, fire);
    gl!.bufferSubData(gl!.ARRAY_BUFFER, a * MOVING * 4, live.subarray(a * MOVING, b * MOVING));
  }
  return {
    most: standIn(gl) ? 1 : 2,
    draw({ w, h, dpr, t, cam, hand, form, calm, much: m, dark }) {
      gl.viewport(0, 0, el.width, el.height);
      gl.clearColor(0, 0, 0, 0);
      gl.clear(gl.COLOR_BUFFER_BIT);
      if (dark) gl.blendFunc(gl.ONE, gl.ONE);
      else gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
      gl.uniform3f(U.to, cam.tx, cam.ty, cam.tz);
      gl.uniform4f(U.turn, Math.cos(cam.yaw), Math.sin(cam.yaw), Math.cos(cam.pitch), Math.sin(cam.pitch));
      gl.uniform4f(U.view, w, h, Math.min(w, 900) * 0.62, cam.dist);
      gl.uniform3f(U.hand, ...hand);
      gl.uniform1f(U.t, t);
      gl.uniform1f(U.dpr, dpr);
      gl.uniform1f(U.form, form);
      gl.uniform1f(U.calm, calm);
      gl.uniform1f(U.much, m);
      gl.uniform1f(U.dark, dark ? 1 : 0);
      gl.drawArrays(gl.POINTS, 0, count);
    },
    flash(id, t, power) {
      const s = spans.get(id);
      if (s) send(s, (i) => ((live[i] = t), (live[i + 1] = power)));
    },
    pass(edge, from, t) {
      const s = runs[edge];
      if (s) send(s, (i) => ((live[i] = t), (live[i + 1] = edges[edge]!.a === from ? 1 : -1)));
    },
    lit(ids) {
      for (const [id, s] of spans) send(s, (i) => (live[i + 2] = !ids ? 1 : ids.has(id) ? 1.25 : 0.14));
      edges.forEach((e, k) => send(runs[k]!, (i) => (live[i + 2] = !ids ? 1 : ids.has(e.a) && ids.has(e.b) ? 2.6 : 0.1)));
    },
    free() {
      for (const b of held) gl.deleteBuffer(b);
      gl.deleteProgram(prog);
    },
  };
}
