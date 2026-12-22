// Plots the hero drawing and the token strips into index.html.
// Run after changing any geometry: bun docs/assets/draw.js
import { readFileSync, writeFileSync } from "node:fs";

const TAU = Math.PI * 2;
const n = (v) => String(Math.round(v * 10) / 10);
const p = ([x, y]) => `${n(x)} ${n(y)}`;
const line = (points) => `M${points.map(p).join("L")}`;

// The shell is one logarithmic spiral. Each turn is GROWTH times wider than the last.
const CENTER = [372, 190];
const GROWTH = 2.55;
const END = (118 / 360) * TAU;
const RADIUS = 186;
const TURNS = 4.2;
const CHAMBER = TAU / 11;
const COMMANDS = 5;

const radius = (a) => RADIUS * GROWTH ** ((a - END) / TAU);
const at = (a, r = radius(a)) => [CENTER[0] + r * Math.cos(a), CENTER[1] + r * Math.sin(a)];

function wall(from, to, step = 0.09) {
  const count = Math.max(2, Math.ceil(Math.abs(to - from) / step));
  return Array.from({ length: count + 1 }, (_, i) => at(from + ((to - from) * i) / count));
}

// A rib joins the outer wall to the wall one turn earlier and bows toward the center of growth.
function rib(a, bow) {
  const inner = at(a - TAU);
  const outer = at(a);
  const mid = at(a - bow, radius(a) * 0.72);
  return { inner, outer, mid, d: `M${p(inner)}Q${p(mid)} ${p(outer)}` };
}

const first = END - TURNS * TAU;
const spiral = line(wall(first, END));

// The living room holds the mouse. The five chambers behind it are the example turn.
const doorway = END - 0.62;
const septa = [];
for (let a = doorway; a > first + TAU; a -= CHAMBER) septa.push(a);

let ribs = "";
for (let a = first + TAU; a < END - 0.05; ) {
  ribs += rib(a, 0.2).d;
  a += TAU / (radius(a) > 75 ? 150 : radius(a) > 30 ? 90 : 44);
}

function chamber(index) {
  const newest = septa[COMMANDS - 1 - index];
  const oldest = newest - CHAMBER;
  const [a, b] = [rib(oldest, 0.2), rib(newest, 0.2)];
  const outer = wall(oldest, newest).slice(1).map(p).join("L");
  const inner = wall(newest - TAU, oldest - TAU)
    .slice(1)
    .map(p)
    .join("L");
  const middle = at((newest + oldest) / 2 - 0.09, radius((newest + oldest) / 2) * 0.7);
  return { d: `${a.d}L${outer}Q${p(b.mid)} ${p(b.inner)}L${inner}Z`, middle };
}
const chambers = Array.from({ length: COMMANDS }, (_, i) => chamber(i));

let ruler = "";
for (let x = 10; x < 640; x += 10) ruler += `M${x} 454v${x % 50 ? -5 : -10}`;

function art() {
  const cells = chambers.map((c, i) => `<path class="cell cell-${i + 1}" d="${c.d}"/>`).join("\n");
  const moves = chambers
    .map(
      (c, i) => `.turn:has(#step-${i + 1}:checked){--pen-x:${n(c.middle[0])}px;--pen-y:${n(c.middle[1])}px}`,
    )
    .join("\n");
  return `<svg class="plot" viewBox="0 -16 640 470" preserveAspectRatio="xMaxYMid slice" role="img" aria-labelledby="plot-title">
<title id="plot-title">A line drawing of a mouse that lives in a spiral shell. Its tail runs along the ground and ends in a terminal cursor.</title>
<style>${moves}</style>
<defs><pattern id="hatch" width="5" height="5" patternUnits="userSpaceOnUse" patternTransform="rotate(45)"><path d="M0 0V5"/></pattern></defs>
<path class="guide" d="M0 372H640M${n(CENTER[0])} -16V454M0 ${n(CENTER[1])}H640"/>
<path class="guide" d="${ruler}"/>
<path class="skin" d="M396 352C412 344 470 336 484 350C492 360 486 374 470 374H392C382 374 382 360 396 352Z"/>
<path class="ink" d="M396 367L392 374M406 366L403 374"/>
<path class="shell-fill" d="${line(wall(END - TAU, END))}Z"/>
<path class="shell-fill" d="M${p(at(END - TAU))}L316 258V364L352 340Z"/>
<path class="ribs" d="${ribs}"/>
${cells}
<path class="ink" d="${septa.map((a) => rib(a, 0.2).d).join("")}"/>
<path class="ink" d="${spiral}"/>
${MOUSE}
<path class="mark" d="M${CENTER[0] - 3} 369h6v6h-6zM${CENTER[0] - 3} -16h6v6h-6zM0 369h6v6h-6zM634 369h6v6h-6z"/>
<path class="tail" d="${TAIL}"/>
<path class="cursor" d="M606 350h11v22h-11z"/>
<g class="gantry"><path class="rail" d="M0 -480V480"/><path class="rail" d="M-640 0H640"/><path class="pen" d="M-4 -4h8v8h-8z"/></g>
</svg>`;
}

// The head is two curves that meet at the nose. Its contour lines join them the way ribs join the shell walls.
const NOSE = [126, 311];
const BROW = [NOSE, [160, 290], [188, 236], [246, 217], [300, 206], [334, 250], [338, 306]];
const JAW = [NOSE, [150, 330], [206, 341], [246, 349], [272, 366], [300, 372], [326, 366]];
const cubic = ([a, b, c, d], t) =>
  [0, 1].map(
    (k) => (1 - t) ** 3 * a[k] + 3 * (1 - t) ** 2 * t * b[k] + 3 * (1 - t) * t * t * c[k] + t ** 3 * d[k],
  );
const along = (curve, t) => (t < 0.5 ? cubic(curve.slice(0, 4), t * 2) : cubic(curve.slice(3), t * 2 - 1));
const path = ([start, ...rest]) => `M${p(start)}C${rest.map(p).join(" ")}`;

let contours = "";
for (let t = 0.985, gap = 0.012; t > 0.5; t -= gap, gap *= 1.09) {
  const [a, b] = [along(BROW, t), along(JAW, t)];
  const bow = Math.hypot(a[0] - b[0], a[1] - b[1]) * 0.24;
  contours += `M${p(a)}Q${n((a[0] + b[0]) / 2 + bow)} ${n((a[1] + b[1]) / 2)} ${p(b)}`;
}

const EAR =
  "M236 238C212 214 212 172 246 158C282 146 314 172 310 210C307 240 282 256 260 253C250 251 242 246 236 238Z";
let folds = "";
for (let i = 0; i < 9; i++) {
  const s = 1 - i * 0.085;
  const q = (x, y) => p([264 + (x - 264) * s, 214 + (y - 214) * s]);
  folds += `M${q(248, 238)}C${q(224, 212)} ${q(230, 178)} ${q(258, 171)}C${q(284, 166)} ${q(301, 186)} ${q(298, 210)}`;
}

const TAIL = "M474 346C500 366 520 372 548 372H604";
const MOUSE = `
<path class="skin" d="M196 230C180 200 188 168 216 162C240 158 256 176 256 204Z"/>
<path class="fold" d="M205 222C196 202 200 180 218 175C230 173 238 180 242 190"/>
<path class="skin" d="M252 352C240 356 224 362 216 368C214 372 218 374 224 374H262C272 374 278 366 276 358Z"/>
<path class="ink" d="M224 367L228 373M234 364L238 373"/>
<path class="skin" d="${path(BROW)}C338 336 334 354 326 366${path([...JAW].reverse()).replace(/^M[^C]*/, "")}Z"/>
<path class="contour" d="${contours}"/>
<path class="skin" d="${EAR}"/>
<path class="fold" d="${folds}"/>
<path class="halo" d="M192 281a9 9 0 1 0 18 0a9 9 0 1 0 -18 0z"/>
<path class="eye" d="M194 281a7 7 0 1 0 14 0a7 7 0 1 0 -14 0z"/>
<path class="glint" d="M197 278.5a2 2 0 1 0 4 0a2 2 0 1 0 -4 0z"/>
<path class="ink" d="M146 321C154 326 164 326 172 320"/>
<path class="whisker" d="M158 309C186 304 212 304 236 312M158 313C184 314 208 320 228 334M156 317C176 324 192 336 204 354"/>
<path class="nose" d="M127 321C117 319 113 308 121 302C130 298 138 305 137 313C136 319 132 322 127 321Z"/>
`;

const strip = (tokens, name) => {
  const lines = tokens / 10000;
  let d = "";
  for (let i = 0; i < Math.floor(lines); i++) d += `M${i + 0.5} 0V1`;
  return `<svg class="strip strip-${name}" viewBox="0 0 131 1" preserveAspectRatio="none" aria-hidden="true"><path d="${d}"/></svg>`;
};

const parts = {
  plot: art(),
  "strip-mouse": strip(106691, "mouse"),
  "strip-codex": strip(1208944, "codex"),
  "strip-claude": strip(1300978, "claude"),
};

if (process.argv[2] === "--preview") {
  console.log(parts.plot);
} else {
  const file = new URL("../index.html", import.meta.url);
  let html = readFileSync(file, "utf8");
  for (const [name, markup] of Object.entries(parts)) {
    const block = new RegExp(`(<!-- ${name}:start -->)[^]*?(<!-- ${name}:end -->)`);
    if (!block.test(html)) throw new Error(`index.html has no ${name} block`);
    html = html.replace(block, (_, open, close) => `${open}\n${markup}\n${close}`);
  }
  writeFileSync(file, html);
}
