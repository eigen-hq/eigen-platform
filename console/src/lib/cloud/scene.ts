// Draws the knowledge cloud (E-468) on a WebGL canvas of its own: entries
// as small lit balls, links as threads, and the eye's depth of field, so
// what it looks at is sharp and the rest steps back. It draws when asked
// and never by itself. Knows places, sizes and light, no entries.

/** Where the eye is: it looks at x, y, z from dist away. */
export type Eye = { x: number; y: number; z: number; yaw: number; pitch: number; dist: number };
export type Ball = { x: number; y: number; z: number; r: number };
/** A thread bends toward its middle point; a and b are how strong it is at its ends. */
export type Thread = { from: Ball; to: Ball; mid: [number, number, number]; a: number; b: number; width: number };
export type Paint = { bg: RGB; shade: RGB; lit: RGB; deep: RGB; bright: RGB; thread: RGB; line: RGB; haze: RGB; hazeAlpha: number; glow: number; dim: number };
export type RGB = [number, number, number];
export type View = { eye: [number, number, number]; right: [number, number, number]; up: [number, number, number]; ahead: [number, number, number]; scale: number; width: number; height: number; cx: number; cy: number };

// Wide, so what is near is large and what is far is small.
const FOV = (62 * Math.PI) / 180;
export const NEAR = 0.6;

/** The eye's axes for a canvas of width and height CSS pixels whose picture is centered at cx, cy. */
export function view(e: Eye, width: number, height: number, cx = width / 2, cy = height / 2): View {
  const [sy, cyaw, sp, cp] = [Math.sin(e.yaw), Math.cos(e.yaw), Math.sin(e.pitch), Math.cos(e.pitch)];
  const ahead: [number, number, number] = [-sy * cp, -sp, -cyaw * cp];
  const right: [number, number, number] = [cyaw, 0, -sy];
  const up: [number, number, number] = [-sy * sp, cp, -cyaw * sp];
  return { eye: [e.x - ahead[0] * e.dist, e.y - ahead[1] * e.dist, e.z - ahead[2] * e.dist], right, up, ahead, scale: Math.min(width, height * 1.5) / 2 / Math.tan(FOV / 2), width, height, cx, cy };
}

/** Where a place is on the canvas in CSS pixels, how far ahead, and how many pixels one unit is there. */
export function project(v: View, x: number, y: number, z: number): { x: number; y: number; far: number; unit: number } {
  const [dx, dy, dz] = [x - v.eye[0], y - v.eye[1], z - v.eye[2]];
  const far = dx * v.ahead[0] + dy * v.ahead[1] + dz * v.ahead[2];
  const unit = v.scale / Math.max(far, 0.001);
  return {
    x: v.cx + (dx * v.right[0] + dy * v.right[1] + dz * v.right[2]) * unit,
    y: v.cy - (dx * v.up[0] + dy * v.up[1] + dz * v.up[2]) * unit,
    far,
    unit,
  };
}

const common = `#version 300 es
precision highp float;
uniform vec3 uEye, uRight, uUp, uAhead;
uniform vec2 uSize, uCenter;
uniform float uScale, uFocus, uLens, uPx, uFogFrom, uFogTo;
vec3 place(vec3 p) { vec3 d = p - uEye; return vec3(dot(d, uRight), dot(d, uUp), dot(d, uAhead)); }
vec2 onto(vec3 v) { return uCenter + vec2(v.x, -v.y) * uScale / v.z; }
vec4 clip(vec2 p) { return vec4(p.x / uSize.x * 2.0 - 1.0, 1.0 - p.y / uSize.y * 2.0, 0.0, 1.0); }
float blur(float far) { return clamp((abs(far - uFocus) / max(far, 0.5) - 0.2) * uLens, 0.0, 26.0); }
float fog(float far) { return clamp((far - uFogFrom) / (uFogTo - uFogFrom), 0.0, 1.0); }
`;

const ballVertex = `${common}
layout(location=0) in vec2 corner;
layout(location=1) in vec4 ball;   // place, radius
layout(location=2) in vec4 look;   // light 0..1 by how open it lies, to 2 lit; alpha, ring, softness
out vec2 at; out float r, soft, mist; out vec4 how; out vec3 here;
void main() {
  vec3 v = place(ball.xyz);
  here = v; how = look; mist = fog(v.z);
  r = ball.w * uScale / max(v.z, 0.001);
  soft = blur(v.z) + look.w * r;
  float reach = max(r, look.z * (r * 1.55 + 2.0)) + soft + 1.5;
  at = corner * reach;
  gl_Position = v.z < ${NEAR.toFixed(1)} ? vec4(2.0, 2.0, 0.0, 1.0) : clip(onto(v) + vec2(at.x, -at.y));
}`;

const ballFragment = `#version 300 es
precision highp float;
uniform vec3 uBg, uShade, uLit, uDeep, uBright, uLamp;
uniform float uLampOn, uPx, uReach, uFlat;
in vec2 at; in float r, soft, mist; in vec4 how; in vec3 here;
out vec4 color;
void main() {
  float d = length(at);
  if (uFlat > 0.5) {
    // Haze: light in the air, thinning out evenly.
    float h = max(0.0, 1.0 - d / (r * 2.0));
    float a = h * h * how.y * (1.0 - mist * 0.5);
    if (a < 0.002) discard;
    color = vec4(uLit * a, a);
    return;
  }
  float edge = max(soft, uPx * 0.75);
  float body = 1.0 - smoothstep(r - edge, r + edge, d);
  // A blurred ball spreads the same light over more room.
  float spread = r / (r + soft * 0.85); spread *= spread;
  vec2 n2 = at / max(r, 0.001);
  float flat2 = min(dot(n2, n2), 1.0);
  vec3 n = vec3(n2, -sqrt(1.0 - flat2));
  // The sky's light from the upper left; with an entry picked, that entry
  // is the lamp: what is near it has its light side toward it.
  vec3 sky = normalize(vec3(-0.5, 0.75, -0.65));
  vec3 to = uLamp - here;
  float away = length(to) / uReach;
  float lamp = uLampOn / (1.0 + away * away * 5.0);
  float a = dot(n, sky) * 0.5 + 0.5;
  float b = dot(n, to / max(length(to), 0.001)) * 0.5 + 0.5;
  float light = mix(a * a, b * b * 1.25, clamp(lamp * 1.4, 0.0, 0.85));
  light = mix(light, 0.5, clamp(soft / max(r, 0.5), 0.0, 1.0) * 0.6);
  light *= 0.5 + 0.5 * min(how.x, 1.0);
  vec3 c = mix(uShade, uLit, clamp(light * 1.15, 0.0, 1.0));
  float shine = pow(max(dot(n, normalize(sky + vec3(0.0, 0.0, -1.0))), 0.0), 26.0);
  c += (uLit - uShade) * shine * 0.35;
  vec3 glow = mix(uDeep, uBright, min(1.0, a * a * 1.1 + shine * 0.5));
  c = mix(c, glow, clamp(how.x - 1.0, 0.0, 1.0));
  c = mix(c, uBg, mist * 0.82 * (1.0 - clamp(how.x - 1.0, 0.0, 1.0) * 0.7));
  float alpha = body * spread * how.y;
  // A person or a company wears a ring.
  float w = max(uPx * 0.6, r * 0.09);
  float ring = how.z * (1.0 - smoothstep(w, w + edge, abs(d - r * 1.5))) * spread * how.y * 0.8;
  float all = max(alpha, ring);
  if (all < 0.003) discard;
  color = vec4(c * all, all);
}`;

// A thread is a band of quads along its bend.
const PARTS = 14;
const threadVertex = `${common}
layout(location=0) in vec2 corner; // along 0..1, side -1..1
layout(location=1) in vec3 from;
layout(location=2) in vec3 to;
layout(location=3) in vec3 mid;
layout(location=4) in vec3 how;    // strength at its ends, width
uniform float uStrength;
out float side, halfWide, alpha, mist;
vec3 bend(float t) { float s = 1.0 - t; return s * s * from + 2.0 * s * t * mid + t * t * to; }
void main() {
  float t = corner.x;
  vec3 v = place(bend(t));
  vec3 w = place(bend(t + (t < 0.5 ? 0.02 : -0.02)));
  vec2 p = onto(v), q = onto(w);
  vec2 dir = (q - p) * (t < 0.5 ? 1.0 : -1.0);
  dir = length(dir) < 0.0001 ? vec2(1.0, 0.0) : normalize(dir);
  float soft = blur(v.z) * 0.6;
  float wide = max(how.z * clamp(uScale / v.z * 0.03, 0.55, 2.2), uPx);
  halfWide = wide * 0.5 + soft;
  side = corner.y * (halfWide + uPx);
  mist = fog(v.z);
  // Long threads are faint on their way and clear where they arrive.
  float way = abs(t - 0.5) * 2.0;
  alpha = mix(how.x, how.y, t) * mix(0.55, 1.0, way * way) * uStrength * wide * 0.5 / halfWide;
  gl_Position = v.z < ${NEAR.toFixed(1)} || w.z < ${NEAR.toFixed(1)} ? vec4(2.0, 2.0, 0.0, 1.0) : clip(p + vec2(-dir.y, dir.x) * side);
}`;
const threadFragment = `#version 300 es
precision highp float;
uniform vec3 uThread;
uniform float uPx;
in float side, halfWide, alpha, mist;
out vec4 color;
void main() {
  float a = (1.0 - smoothstep(halfWide - uPx * 0.5, halfWide + uPx, abs(side))) * alpha * (1.0 - mist * 0.8);
  if (a < 0.002) discard;
  color = vec4(uThread * a, a);
}`;

export type Scene = {
  /** Threads that stay, drawn at one strength, and those lit now. */
  threads(all: Thread[], lit: Thread[]): void;
  draw(d: { view: View; balls: Float32Array; looks: Float32Array; count: number; haze: Float32Array; hazeLooks: Float32Array; hazes: number; paint: Paint; focus: number; lens: number; lamp: [number, number, number] | null; reach: number; strength: number; fog: [number, number]; dpr: number }): void;
  free(): void;
};

/** The scene on canvas, or null where the browser has no WebGL 2. */
export function scene(canvas: HTMLCanvasElement): Scene | null {
  const gl = canvas.getContext("webgl2", { alpha: false, antialias: false, powerPreference: "low-power" });
  if (!gl) return null;
  const program = (vertex: string, fragment: string) => {
    const p = gl.createProgram()!;
    for (const [type, source] of [[gl.VERTEX_SHADER, vertex], [gl.FRAGMENT_SHADER, fragment]] as const) {
      const s = gl.createShader(type)!;
      gl.shaderSource(s, source);
      gl.compileShader(s);
      gl.attachShader(p, s);
      if (!gl.getShaderParameter(s, gl.COMPILE_STATUS) && !gl.isContextLost()) throw new Error(gl.getShaderInfoLog(s) ?? "shader");
    }
    gl.linkProgram(p);
    if (!gl.getProgramParameter(p, gl.LINK_STATUS) && !gl.isContextLost()) throw new Error(gl.getProgramInfoLog(p) ?? "program");
    const places = new Map<string, WebGLUniformLocation | null>();
    return { p, at: (name: string) => (places.has(name) ? places.get(name)! : (places.set(name, gl.getUniformLocation(p, name)), places.get(name)!)) };
  };
  const balls = program(ballVertex, ballFragment);
  const threads = program(threadVertex, threadFragment);

  const buffer = (data: Float32Array, use: number) => {
    const b = gl.createBuffer()!;
    gl.bindBuffer(gl.ARRAY_BUFFER, b);
    gl.bufferData(gl.ARRAY_BUFFER, data, use);
    return b;
  };
  const square = buffer(new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
  const band = buffer(new Float32Array(Array.from({ length: PARTS + 1 }, (_, i) => [i / PARTS, -1, i / PARTS, 1]).flat()), gl.STATIC_DRAW);
  // The same attributes over one buffer per use.
  const bind = (shape: WebGLBuffer, size: number, parts: [WebGLBuffer, number[]][]) => {
    const vao = gl.createVertexArray()!;
    gl.bindVertexArray(vao);
    gl.bindBuffer(gl.ARRAY_BUFFER, shape);
    gl.enableVertexAttribArray(0);
    gl.vertexAttribPointer(0, size, gl.FLOAT, false, 0, 0);
    let location = 1;
    for (const [b, sizes] of parts) {
      gl.bindBuffer(gl.ARRAY_BUFFER, b);
      const stride = sizes.reduce((s, n) => s + n, 0) * 4;
      let offset = 0;
      for (const n of sizes) {
        gl.enableVertexAttribArray(location);
        gl.vertexAttribPointer(location, n, gl.FLOAT, false, stride, offset);
        gl.vertexAttribDivisor(location++, 1);
        offset += n * 4;
      }
    }
    gl.bindVertexArray(null);
    return vao;
  };
  const none = new Float32Array();
  const [ballAt, ballLook, hazeAt, hazeLook, allThreads, litThreads] = Array.from({ length: 6 }, () => buffer(none, gl.DYNAMIC_DRAW)) as [WebGLBuffer, WebGLBuffer, WebGLBuffer, WebGLBuffer, WebGLBuffer, WebGLBuffer];
  const ballVao = bind(square, 2, [[ballAt, [4]], [ballLook, [4]]]);
  const hazeVao = bind(square, 2, [[hazeAt, [4]], [hazeLook, [4]]]);
  const allVao = bind(band, 2, [[allThreads, [3, 3, 3, 3]]]);
  const litVao = bind(band, 2, [[litThreads, [3, 3, 3, 3]]]);
  const fill = (b: WebGLBuffer, data: Float32Array) => {
    gl.bindBuffer(gl.ARRAY_BUFFER, b);
    gl.bufferData(gl.ARRAY_BUFFER, data, gl.DYNAMIC_DRAW);
  };
  const packed = (ts: Thread[]) => {
    const out = new Float32Array(ts.length * 12);
    ts.forEach((t, i) => out.set([t.from.x, t.from.y, t.from.z, t.to.x, t.to.y, t.to.z, ...t.mid, t.a, t.b, t.width], i * 12));
    return out;
  };
  const many = { all: 0, lit: 0 };

  return {
    threads(all, lit) {
      fill(allThreads, packed(all));
      fill(litThreads, packed(lit));
      [many.all, many.lit] = [all.length, lit.length];
    },
    draw(d) {
      const v = d.view;
      const [w, h] = [Math.round(v.width * d.dpr), Math.round(v.height * d.dpr)];
      if (canvas.width !== w || canvas.height !== h) [canvas.width, canvas.height] = [w, h];
      gl.viewport(0, 0, w, h);
      gl.clearColor(...d.paint.bg, 1);
      gl.clear(gl.COLOR_BUFFER_BIT);
      gl.enable(gl.BLEND);
      gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
      for (const g of [balls, threads]) {
        gl.useProgram(g.p);
        gl.uniform3f(g.at("uEye"), ...v.eye);
        gl.uniform3f(g.at("uRight"), ...v.right);
        gl.uniform3f(g.at("uUp"), ...v.up);
        gl.uniform3f(g.at("uAhead"), ...v.ahead);
        gl.uniform2f(g.at("uSize"), v.width, v.height);
        gl.uniform2f(g.at("uCenter"), v.cx, v.cy);
        gl.uniform1f(g.at("uScale"), v.scale);
        gl.uniform1f(g.at("uFocus"), d.focus);
        gl.uniform1f(g.at("uLens"), d.lens);
        gl.uniform1f(g.at("uPx"), 1 / d.dpr);
        gl.uniform1f(g.at("uFogFrom"), d.fog[0]);
        gl.uniform1f(g.at("uFogTo"), d.fog[1]);
      }
      // The haze around each group, then the threads, then the balls.
      const ball = (vao: WebGLVertexArrayObject, n: number, shade: RGB, lit: RGB, flat = false) => {
        gl.useProgram(balls.p);
        gl.uniform3f(balls.at("uBg"), ...d.paint.bg);
        gl.uniform3f(balls.at("uShade"), ...shade);
        gl.uniform3f(balls.at("uLit"), ...lit);
        gl.uniform3f(balls.at("uDeep"), ...d.paint.deep);
        gl.uniform3f(balls.at("uBright"), ...d.paint.bright);
        const lamp: RGB = d.lamp ? project3(v, d.lamp) : [0, 0, 0];
        gl.uniform3f(balls.at("uLamp"), ...lamp);
        gl.uniform1f(balls.at("uLampOn"), d.lamp ? 1 : 0);
        gl.uniform1f(balls.at("uReach"), d.reach);
        gl.uniform1f(balls.at("uFlat"), flat ? 1 : 0);
        gl.bindVertexArray(vao);
        gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, n);
      };
      fill(hazeAt, d.haze);
      fill(hazeLook, d.hazeLooks);
      ball(hazeVao, d.hazes, d.paint.haze, d.paint.haze, true);
      gl.useProgram(threads.p);
      const strand = (vao: WebGLVertexArrayObject, n: number, color: RGB, strength: number) => {
        gl.uniform3f(threads.at("uThread"), ...color);
        gl.uniform1f(threads.at("uStrength"), strength);
        gl.bindVertexArray(vao);
        gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, (PARTS + 1) * 2, n);
      };
      strand(allVao, many.all, d.paint.thread, d.strength);
      strand(litVao, many.lit, d.paint.line, 1);
      fill(ballAt, d.balls);
      fill(ballLook, d.looks);
      ball(ballVao, d.count, d.paint.shade, d.paint.lit);
      gl.bindVertexArray(null);
    },
    free() {
      gl.getExtension("WEBGL_lose_context")?.loseContext();
    },
  };
}

/** A place as the eye sees it: right, up and ahead of it. */
function project3(v: View, [x, y, z]: [number, number, number]): [number, number, number] {
  const [dx, dy, dz] = [x - v.eye[0], y - v.eye[1], z - v.eye[2]];
  const dot = (a: [number, number, number]) => dx * a[0] + dy * a[1] + dz * a[2];
  return [dot(v.right), dot(v.up), dot(v.ahead)];
}

/** A CSS color (#rrggbb) as the shaders take it. */
export const rgb = (hex: string): RGB => [1, 3, 5].map((i) => parseInt(hex.trim().slice(i, i + 2), 16) / 255) as RGB;
