// Thousands of points of light at once (E-1910). Put on a canvas one by one
// they take a browser longer than a frame lasts, and everything else on the
// page waits. So they are gathered, the graphics card draws them all in one
// go, and the canvas gets them as one picture: the same light at the same
// place. Without a graphics card, and where there are few, they are stamped
// one by one as ever.
import type { RGB } from "../motion";
import { standIn } from "./card";

/** A point of light, as a picture and as what it is made of. */
export type Spark = { img: ImageBitmap; c: RGB; core: number };

const VERT = `
attribute vec4 a_at; attribute vec4 a_of; uniform vec3 u_of; varying vec4 v_c; varying float v_core;
void main() {
  gl_Position = vec4(a_at.x / u_of.x * 2.0 - 1.0, 1.0 - a_at.y / u_of.y * 2.0, 0.0, 1.0);
  gl_PointSize = a_at.z * u_of.z; v_c = vec4(a_of.rgb * a_at.w, a_at.w); v_core = a_of.w;
}`;
const FRAG = `
precision highp float; varying vec4 v_c; varying float v_core;
void main() {
  float d = length(gl_PointCoord - 0.5) * 2.0, e = v_core + 0.12; if (d >= 1.0) discard;
  gl_FragColor = v_c * (d < v_core ? 1.0 - 0.05 * d / v_core : d < e ? 0.95 - 0.65 * (d - v_core) / 0.12 : 0.3 * (1.0 - d) / (1.0 - e));
}`;

type Card = { el: HTMLCanvasElement; gl: WebGLRenderingContext; of: WebGLUniformLocation | null };
let card: Card | undefined, asked = false;
/** One for all pictures of the page: a browser has only few to give. */
function take(): Card | undefined {
  if (asked) return card && !card.gl.isContextLost() ? card : undefined;
  asked = true;
  const el = document.createElement("canvas"), gl = el.getContext("webgl", { alpha: true, premultipliedAlpha: true, antialias: false, depth: false, failIfMajorPerformanceCaveat: true });
  if (!gl || standIn(gl)) return;
  const p = gl.createProgram()!;
  for (const [kind, text] of [[gl.VERTEX_SHADER, VERT], [gl.FRAGMENT_SHADER, FRAG]] as const) {
    const s = gl.createShader(kind)!;
    gl.shaderSource(s, text);
    gl.compileShader(s);
    gl.attachShader(p, s);
  }
  gl.linkProgram(p);
  if (!gl.getProgramParameter(p, gl.LINK_STATUS)) return;
  gl.useProgram(p);
  gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
  for (const [i, name] of ["a_at", "a_of"].entries()) {
    const at = gl.getAttribLocation(p, name);
    gl.enableVertexAttribArray(at);
    gl.vertexAttribPointer(at, 4, gl.FLOAT, false, 32, i * 16);
  }
  gl.enable(gl.BLEND);
  return (card = { el, gl, of: gl.getUniformLocation(p, "u_of") });
}

/** While nothing else happens: asking a browser for the graphics card takes a moment. */
export const warm = (): void => void take();

/** From so many on, and on a canvas this large, one picture is quicker than each for itself. */
const MANY = 250, LARGE = 90_000;
/** Gathers points of light for a canvas; flush puts them on it, as the canvas mixes at that moment. */
export function stamps(ctx: CanvasRenderingContext2D) {
  let n = 0, at = new Float32Array(8 * 512);
  const of: Spark[] = [];
  return {
    /** One around x and y, z wide. */
    put(s: Spark, x: number, y: number, z: number, alpha: number): void {
      if (alpha <= 0.002) return;
      if (n * 8 === at.length) {
        const more = new Float32Array(at.length * 2);
        more.set(at);
        at = more;
      }
      const i = n * 8;
      at[i] = x;
      at[i + 1] = y;
      at[i + 2] = z;
      at[i + 3] = alpha > 1 ? 1 : alpha;
      at[i + 4] = s.c[0] / 255;
      at[i + 5] = s.c[1] / 255;
      at[i + 6] = s.c[2] / 255;
      at[i + 7] = s.core;
      of[n++] = s;
    },
    flush(dpr: number): void {
      const { width: W, height: H } = ctx.canvas, k = n > MANY && W * H > LARGE ? take() : undefined;
      if (k) {
        const { el, gl } = k;
        if (el.width < W || el.height < H) [el.width, el.height] = [Math.max(el.width, W), Math.max(el.height, H)];
        gl.viewport(0, 0, W, H);
        gl.clearColor(0, 0, 0, 0);
        gl.clear(gl.COLOR_BUFFER_BIT);
        gl.blendFunc(gl.ONE, ctx.globalCompositeOperation === "lighter" ? gl.ONE : gl.ONE_MINUS_SRC_ALPHA);
        gl.uniform3f(k.of, W / dpr, H / dpr, dpr);
        gl.bufferData(gl.ARRAY_BUFFER, at.subarray(0, n * 8), gl.STREAM_DRAW);
        gl.drawArrays(gl.POINTS, 0, n);
        ctx.globalAlpha = 1;
        ctx.drawImage(el, 0, el.height - H, W, H, 0, 0, W / dpr, H / dpr);
      } else
        for (let i = 0; i < n; i++) {
          const z = at[i * 8 + 2]!;
          ctx.globalAlpha = at[i * 8 + 3]!;
          ctx.drawImage(of[i]!.img, at[i * 8]! - z / 2, at[i * 8 + 1]! - z / 2, z, z);
        }
      n = 0;
    },
  };
}
