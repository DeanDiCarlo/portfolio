type Point = [x: number, y: number, depth: number];

const width = 540;
const height = 332;
const pi = Math.PI;

function project(x: number, y: number, z: number): Point {
  return [270 + 82 * (.93 * x - .37 * y), 166 + 82 * (.17 * x + .43 * y - .89 * z), .33 * x + .83 * y + .46 * z];
}

function surface(u: number, t: number): Point {
  const v = 2 * t - 1;
  const turn = 1.17 * Math.sin(2.15 * pi * u - .85) - .22;
  const span = v * (.89 + .25 * Math.sin(pi * u));
  const fold = .42 * (v * v - .24) * Math.sin(2.7 * pi * u + .4);
  return project(
    5.1 * (u - .5) + .1 * v * Math.sin(pi * u),
    span * Math.cos(turn) - fold * Math.sin(turn) + .22 * Math.sin(2 * pi * u),
    span * Math.sin(turn) + fold * Math.cos(turn) + .68 * Math.sin(2.65 * pi * u + .95) + .22 * Math.cos(5.5 * pi * u),
  );
}

function depthMap() {
  const depth = new Float32Array(width * height).fill(-Infinity);
  const cols = 112;
  const rows = 34;
  const points = Array.from({ length: cols + 1 }, (_, i) =>
    Array.from({ length: rows + 1 }, (_, j) => surface(i / cols, j / rows)));

  function paint([ax, ay, az]: Point, [bx, by, bz]: Point, [cx, cy, cz]: Point) {
    const area = (by - cy) * (ax - cx) + (cx - bx) * (ay - cy);
    if (Math.abs(area) < 1e-6) return;
    for (let y = Math.max(0, Math.floor(Math.min(ay, by, cy))); y <= Math.min(height - 1, Math.ceil(Math.max(ay, by, cy))); y++) {
      for (let x = Math.max(0, Math.floor(Math.min(ax, bx, cx))); x <= Math.min(width - 1, Math.ceil(Math.max(ax, bx, cx))); x++) {
        const a = ((by - cy) * (x - cx) + (cx - bx) * (y - cy)) / area;
        const b = ((cy - ay) * (x - cx) + (ax - cx) * (y - cy)) / area;
        const c = 1 - a - b;
        if (Math.min(a, b, c) >= 0) depth[y * width + x] = Math.max(depth[y * width + x], a * az + b * bz + c * cz);
      }
    }
  }

  for (let i = 0; i < cols; i++) {
    for (let j = 0; j < rows; j++) {
      paint(points[i][j], points[i + 1][j], points[i][j + 1]);
      paint(points[i + 1][j], points[i + 1][j + 1], points[i][j + 1]);
    }
  }
  return depth;
}

function engraving() {
  const depth = depthMap();
  function trace(sample: (t: number) => Point, count: number) {
    let path = "";
    let drawing = false;
    for (let i = 0; i <= count; i++) {
      const [x, y, z] = sample(i / count);
      const visible = z >= (depth[Math.round(y) * width + Math.round(x)] ?? -Infinity) - .038;
      if (visible) path += `${drawing ? "L" : "M"}${x.toFixed(1)},${y.toFixed(1)}`;
      drawing = visible;
    }
    return path;
  }

  const u = .79;
  return {
    longitudinal: Array.from({ length: 23 }, (_, i) => trace((t) => surface(t, i / 22), 450)).join(""),
    transverse: Array.from({ length: 48 }, (_, i) => trace((t) => surface(i / 47, t), 220)).join(""),
    section: trace((t) => surface(u, t), 220),
    points: [surface(u, 0), surface(u, .5), surface(u, 1)],
  };
}

const mesh = engraving();

export function WaveEngraving() {
  const [calloutX, calloutY] = mesh.points.reduce((a, b) => a[1] < b[1] ? a : b);
  return (
    <svg className="wave-engraving" viewBox={`0 0 ${width} ${height}`} fill="none" aria-hidden="true">
      <defs>
        <pattern id="draft-grid" width="15" height="15" patternUnits="userSpaceOnUse">
          <circle cx="2" cy="2" r=".7" fill="#686556" />
        </pattern>
        <radialGradient id="draft-fade" gradientTransform="translate(.5 .49) scale(.63 .60)">
          <stop offset=".24" stopColor="white" stopOpacity=".68" />
          <stop offset="1" stopColor="white" stopOpacity="0" />
        </radialGradient>
        <mask id="draft-mask"><rect width={width} height={height} fill="url(#draft-fade)" /></mask>
      </defs>
      <rect width={width} height={height} fill="url(#draft-grid)" mask="url(#draft-mask)" opacity=".48" />
      <g stroke="#7e796c" strokeWidth=".65" opacity=".66">
        <path d="M35 51v12m-6-6h12m446 218v12m-6-6h12M44 258v31l28 12m-28-12-15 14" />
        <path d="M44 289h433M44 289V63" strokeDasharray="1 5" opacity=".65" />
        <path d="M112 285v8m53-8v8m53-8v8m53-8v8m53-8v8m53-8v8m53-8v8M40 236h8m-8-54h8m-8-54h8" opacity=".55" />
      </g>
      <g className="wave-label" fill="#6b6355">
        <text x="44" y="13">FIG. 01 / SURFACE STUDY</text>
        <text x="38" y="253">z</text><text x="77" y="306">x</text><text x="22" y="309">y</text>
        <text x="478" y="307" textAnchor="end">MESH / 23 × 48</text>
      </g>
      <g stroke="#27271f" strokeLinejoin="round">
        <path d={mesh.transverse} strokeWidth=".66" opacity=".77" />
        <path d={mesh.longitudinal} strokeWidth=".83" opacity=".91" />
      </g>
      <g stroke="var(--accent)" strokeWidth="1.4">
        <path d={mesh.section} />
        <path d={`M${calloutX},${calloutY}l24,-26h27`} strokeWidth=".8" strokeDasharray="2.5 3" />
        {mesh.points.map(([x, y], index) => <circle key={index} cx={x} cy={y} r="2.4" fill="var(--paper)" />)}
        <circle cx="487" cy="281" r="2" fill="var(--accent)" stroke="none" />
      </g>
      <text className="wave-label" x={calloutX + 55} y={calloutY - 23} fill="var(--accent)">A–A</text>
    </svg>
  );
}
