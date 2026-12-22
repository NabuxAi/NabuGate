import { useEffect, useRef } from 'react';

/*
 * The gate. Nabu was Babylon's god of scribes, and Babylon's gate was built of
 * blue-glazed brick; this is that gate, with a request (the gold light) going
 * through it. Scrolling flies the camera from the road outside, under the arch
 * and down the vault.
 *
 * One fragment shader on one full-screen triangle, no library and nothing to
 * download: the scene is solved per pixel. Where a ray meets the front wall is
 * arithmetic; inside, a few steps through the arch's 2D outline find the wall,
 * because the vault has the same outline all the way down.
 *
 * It only draws while it is on screen and the tab is visible, at 30 frames a
 * second when nobody is scrolling, and lowers its own resolution on a device
 * that cannot keep up. Without WebGL the CSS drawing behind it stays.
 */

const VERT = 'attribute vec2 a;void main(){gl_Position=vec4(a,0.,1.);}';

const FRAG = `
precision highp float;
uniform vec2 res;
uniform float time, prog, shift, lift, far;

const float W = .62;      // half the arch's width
const float SPRING = .22; // where the straight wall becomes the arch
const float FLOOR = -1.;
const float DEEP = 15.;   // how far the vault runs
const float FOV = 1.12;

const vec3 LAPIS = vec3(.055, .135, .52);
const vec3 GLAZE = vec3(.30, .46, 1.);
const vec3 GOLD  = vec3(.96, .67, .25);
const vec3 LIGHT = vec3(.62, .74, 1.);
const vec3 EMBER = vec3(.85, .36, .22);

float hash(vec2 p){ p = fract(p * vec2(123.34, 456.21)); p += dot(p, p + 45.32); return fract(p.x * p.y); }

float arch(vec2 q){
  if (q.y > SPRING) return length(q - vec2(0., SPRING)) - W;
  return max(abs(q.x) - W, FLOOR - q.y);
}

// A course of glazed brick: x = tone of this brick, y = 1 on its face, 0 in the joint.
vec2 brick(vec2 p, vec2 size, float soft){
  float row = floor(p.y / size.y);
  p.x += mod(row, 2.) * size.x * .5;
  vec2 cell = floor(p / size), f = abs(fract(p / size) - .5) * size;
  vec2 edge = size * .5 - f;
  float face = smoothstep(.004, .004 + soft, min(edge.x, edge.y));
  return vec2(hash(cell + row * 7.), face);
}

// The daisy the Ishtar Gate repeats along its borders.
float rosette(vec2 p, float r, float soft){
  float a = atan(p.y, p.x), d = length(p) / r;
  float petals = .62 + .38 * abs(cos(a * 4.));
  float f = smoothstep(petals, petals - soft / r - .08, d);
  return f * smoothstep(.2, .3, d) + smoothstep(.17, .1, d) * .9;
}

vec3 outside(vec2 q, float px, float glow){
  float d = arch(q);
  // Crenellated skyline: two towers, a lower wall between them.
  float tower = step(1.32, abs(q.x));
  float top = mix(1.16, 1.5, tower);
  float tooth = abs(fract(q.x / .3) - .5) * .3;
  top += .075 * step(tooth, .1) + .06 * step(tooth, .05);
  if (q.y > top) {
    vec3 sky = mix(vec3(.022, .034, .092), vec3(.008, .014, .045), smoothstep(1., 2.4, q.y));
    sky += EMBER * .16 * exp(-(q.y - 1.) * 2.6);
    vec2 s = floor(q * 46.);
    sky += vec3(.7, .8, 1.) * step(.9955, hash(s)) * smoothstep(.6, 0., length(fract(q * 46.) - .5)) * .55;
    return sky;
  }
  vec2 b = brick(q, vec2(.15, .055), px);
  vec3 col = LAPIS * (.62 + .5 * b.x) * mix(.45, 1., b.y);
  // Borders: rows of daisies between gold courses.
  float band = min(abs(q.y - .98), abs(q.y + .1 + 2. * tower));
  float rows = smoothstep(.078, .074, band);
  vec2 rp = vec2((fract(q.x / .19) - .5) * .19, (abs(q.y - .98) < .2) ? q.y - .98 : q.y + .1);
  if (tower < .5 && q.y < .5) rows = 0.;
  col = mix(col, LAPIS * .55, rows);
  col += rows * rosette(rp, .058, px) * mix(vec3(.75, .8, .92), GOLD, .35) * .5;
  col = mix(col, GOLD * .42, smoothstep(.008 + px, .008, abs(band - .086)) * step(tower < .5 ? .5 : -9., q.y));
  // The arch's own frame, bricks laid around it.
  float ang = q.y > SPRING ? W * atan(q.y - SPRING, q.x) : (q.x > 0. ? q.y - SPRING : W * 3.1416 + SPRING - q.y);
  if (d < .25) {
    vec2 v = brick(vec2(d, ang), vec2(.5, .072), px);
    col = LAPIS * (1. + .5 * v.x) * mix(.4, 1., v.y);
    vec2 fp = vec2(d - .125, (fract(ang / .19) - .5) * .19);
    col += rosette(fp, .062, px) * mix(vec3(.8, .86, 1.), GOLD, .45) * .8;
    col = mix(col, GOLD * .9, smoothstep(.012 + px, .012, abs(d - .235)) + smoothstep(.014 + px, .014, abs(d - .016)));
  }
  // What lights the wall is what comes out of the gate.
  float fall = exp(-max(d, 0.) * 1.75);
  col *= .2 + fall * 1.25 * glow;
  col += GLAZE * .05 * fall * glow;
  col += EMBER * .055 * smoothstep(.2, 1.5, q.y);
  return col;
}

vec3 inside(vec2 q, float z, float px, float glow){
  float a = 0., u, side = sign(q.x);
  bool ground = q.y < FLOOR + .012;
  if (q.y > SPRING) { a = atan(q.y - SPRING, abs(q.x)); u = SPRING + W * a; } else u = q.y;
  float toEnd = DEEP - z;
  float lit = 7.5 / (1.6 + toEnd * toEnd * .2);
  vec3 col;
  if (ground) {
    vec2 b = brick(vec2(z, q.x), vec2(.55, .31), px);
    col = vec3(.09, .13, .3) * (.7 + .5 * b.x) * mix(.4, 1., b.y);
    // Polished stone gives the light back along the middle.
    col += LIGHT * (.1 + .32 * lit) * exp(-q.x * q.x * 9.) * (.55 + .45 * b.y) * .6;
  } else {
    vec2 b = brick(vec2(z, u), vec2(.24, .082), px);
    col = LAPIS * (.8 + .85 * b.x) * mix(.36, 1., b.y);
    // Every so often a brick catches the light on its glaze.
    col += GLAZE * step(.86, b.x) * b.y * .16;
    float border = smoothstep(.1, .096, abs(u - .1));
    vec2 rp = vec2((fract(z / .26) - .5) * .26, u - .1);
    col = mix(col, LAPIS * .6, border);
    col += border * rosette(rp, .075, px) * mix(vec3(.8, .86, 1.), GOLD, .4) * .8;
    col = mix(col, GOLD * .7, smoothstep(.012 + px, .012, abs(abs(u - .1) - .11)));
  }
  // Ribs, one after another down the vault.
  float rib = abs(mod(z, 1.5) - .75);
  float ribs = ground ? 0. : smoothstep(.07 + px, .07, rib);
  // Rounded, so the light picks out the middle of each one.
  float bevel = clamp(1. - pow(rib / .07, 2.), 0., 1.);
  col = mix(col, GOLD * (.3 + .75 * bevel) * vec3(1., .9, .8), ribs);
  float wave = .5 + .5 * sin(z * 1.1 - time * .9);
  col *= .24 + lit * 1.15 + .1 * wave;
  col += GOLD * exp(-rib * 13.) * .11 * (ground ? .4 : 1.);
  // Air in the vault fills with the light at its end.
  float fog = 1. - exp(-z * .055);
  col = mix(col, LIGHT * (.26 + lit * .34), clamp(fog * (.36 + .3 * glow), 0., 1.));
  return col * mix(1., glow, .7);
}

void main(){
  vec2 uv = (gl_FragCoord.xy - .5 * res) / res.y;
  float go = smoothstep(0., .52, prog);
  uv.x -= shift * (1. - go);
  uv.y -= lift * (1. - go);
  // Out on the road, under the arch, then slowly down the vault.
  float cam = mix(-far, .9, go * go * (3. - 2. * go)) + 6.5 * smoothstep(.4, 1., prog);
  vec2 eye = vec2(.012 * sin(time * .3), -.16 + .008 * sin(time * .47));
  vec2 rd = uv * FOV;
  float flash = exp(-pow((prog - .47) / .12, 2.));
  float glow = (1. + .8 * flash) * mix(1., .3, smoothstep(.5, .72, prog));

  float start = max(0., -cam);
  vec2 q = eye + rd * start;
  float soft = 1.6 / res.y;
  vec3 col;
  float fall = (FLOOR - eye.y) / min(rd.y, -1e-4);
  if (cam < 0. && rd.y < 0. && fall < start) {
    // The road up to the gate, with the light lying across it.
    vec2 g = vec2(eye.x + rd.x * fall, start - fall);
    vec2 b = brick(vec2(g.y, g.x), vec2(.5, .34), soft * fall * 3.);
    col = vec3(.028, .04, .115) * (.7 + .6 * b.x) * mix(.5, 1., b.y);
    float beam = smoothstep(W * (1.15 + g.y * .28), W * .15, abs(g.x));
    col += (LIGHT * .3 + GLAZE * .16) * beam * exp(-g.y * .62) * (.6 + .4 * b.y) * glow;
    col += GLAZE * .05 * exp(-g.y * 1.4);
  } else if (cam < 0. && arch(q) > 0.) {
    col = outside(q, soft * start, glow);
  } else {
    float len = max(length(rd), 1e-4), s = 0., d = 0.;
    for (int i = 0; i < 26; i++) {
      d = -arch(q + rd * s);
      if (d < .0015) break;
      s += d / len;
      if (s > DEEP) break;
    }
    float z = max(cam, 0.) + s;
    if (z > DEEP) col = mix(LAPIS * 1.6, LIGHT * 1.1, clamp(glow, 0., 1.)) * mix(.5, 1., clamp(glow, 0., 1.)) * max(glow, 1.);
    else col = inside(q + rd * s, z, soft * (start + s) * 1.4, glow);
  }
  // The light at the end, spilling past its own edge.
  float end = DEEP - cam;
  vec2 c = uv - (vec2(0., -.2) - eye) / (end * FOV);
  float open = cam < 0. ? smoothstep(.05, -.12, arch(q)) : 1.;
  col += LIGHT * glow * (.012 / (dot(c, c) + .012)) * .55 * mix(.55, 1., open);

  // The request: it waits outside, then goes ahead of the camera.
  float lead = mix(far - 1.05, 3.1, smoothstep(.02, .5, prog)) + .05 * sin(time * 1.3);
  vec2 at = (vec2(.05 * sin(time * .8), -.5 + .03 * sin(time * 1.9)) - eye) / (lead * FOV);
  float r = length(uv - at) * lead;
  float ball = smoothstep(.052, .03, r) + .013 / (r * r + .013) * .5 + .0016 / (abs(uv.y - at.y) * lead + .012) * exp(-r * 2.4) * .5;
  col += GOLD * ball * (1. - smoothstep(.8, 1., prog));

  vec2 frame = uv / vec2(res.x / res.y, 1.);
  col *= 1. - .95 * dot(frame, frame);
  col = col / (1. + max(max(col.r, col.g), col.b) * .32) * 1.2;
  col = pow(max(col, 0.), vec3(.96));
  col += (hash(gl_FragCoord.xy + fract(time)) - .5) / 160.;
  gl_FragColor = vec4(col, 1.);
}`;

function compile(gl) {
  const program = gl.createProgram();
  for (const [type, src] of [[gl.VERTEX_SHADER, VERT], [gl.FRAGMENT_SHADER, FRAG]]) {
    const shader = gl.createShader(type);
    gl.shaderSource(shader, src);
    gl.compileShader(shader);
    if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS) && !gl.isContextLost()) {
      console.warn('gate shader:', gl.getShaderInfoLog(shader));
      return null;
    }
    gl.attachShader(program, shader);
  }
  gl.linkProgram(program);
  return gl.getProgramParameter(program, gl.LINK_STATUS) ? program : null;
}

/* `progress` is a ref the hero's scene writes; `side` is where the gate stands
   at the start: -1 left, 1 right. */
export default function Gate({ progress, side, motion }) {
  const canvas = useRef(null);
  const place = useRef(side);
  place.current = side;

  useEffect(() => {
    const el = canvas.current;
    const gl = el.getContext('webgl', { alpha: false, antialias: false, depth: false, powerPreference: 'low-power' });
    const program = gl && compile(gl);
    if (!program) return undefined;
    gl.useProgram(program);
    gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);
    gl.enableVertexAttribArray(0);
    gl.bindAttribLocation(program, 0, 'a');
    gl.vertexAttribPointer(gl.getAttribLocation(program, 'a'), 2, gl.FLOAT, false, 0, 0);
    const u = Object.fromEntries(['res', 'time', 'prog', 'shift', 'lift', 'far'].map((n) => [n, gl.getUniformLocation(program, n)]));

    let scale = window.matchMedia('(pointer: coarse)').matches ? 0.8 : 1;
    let frame = 0;
    let visible = true;
    let drawnAt = 0;
    let drawnProgress = -1;
    let slow = 0;

    const size = () => {
      const dpr = Math.min(window.devicePixelRatio || 1, 1.5) * scale;
      el.width = Math.max(1, Math.round(el.clientWidth * dpr));
      el.height = Math.max(1, Math.round(el.clientHeight * dpr));
    };
    const draw = (now) => {
      const ratio = el.width / el.height;
      const tall = ratio < 0.9;
      gl.viewport(0, 0, el.width, el.height);
      gl.uniform2f(u.res, el.width, el.height);
      gl.uniform1f(u.time, motion ? now / 1000 : 2);
      gl.uniform1f(u.prog, motion ? progress.current : 0);
      gl.uniform1f(u.shift, tall ? 0 : place.current * Math.min(0.46, ratio * 0.25));
      gl.uniform1f(u.lift, tall ? 0.17 : 0.02);
      gl.uniform1f(u.far, tall ? 3.6 : 2.5);
      gl.drawArrays(gl.TRIANGLES, 0, 3);
      drawnProgress = progress.current;
    };
    const loop = (now) => {
      frame = requestAnimationFrame(loop);
      const scrolling = progress.current !== drawnProgress;
      const gap = now - drawnAt;
      if (!scrolling && gap < 32) return;
      // Several late frames in a row while scrolling: draw fewer pixels.
      if (scrolling && gap > 30 && gap < 200) slow += 1; else slow = Math.max(0, slow - 1);
      if (slow > 8 && scale > 0.45) { scale *= 0.75; slow = 0; size(); }
      drawnAt = now;
      draw(now);
    };
    const run = () => {
      cancelAnimationFrame(frame);
      frame = 0;
      if (motion && visible && document.visibilityState === 'visible') frame = requestAnimationFrame(loop);
    };

    const onSize = new ResizeObserver(() => { size(); draw(performance.now()); });
    onSize.observe(el);
    const onScreen = new IntersectionObserver(([e]) => { visible = e.isIntersecting; run(); });
    onScreen.observe(el);
    const onLost = (e) => { e.preventDefault(); el.classList.remove('is-on'); cancelAnimationFrame(frame); frame = 0; };
    el.addEventListener('webglcontextlost', onLost);
    document.addEventListener('visibilitychange', run);
    size();
    draw(performance.now());
    el.classList.add('is-on');
    run();
    return () => {
      cancelAnimationFrame(frame);
      onSize.disconnect();
      onScreen.disconnect();
      el.removeEventListener('webglcontextlost', onLost);
      document.removeEventListener('visibilitychange', run);
      gl.deleteProgram(program);
    };
  }, [motion, progress]);

  return (
    <div className="cn-gate" aria-hidden="true">
      <canvas ref={canvas} />
    </div>
  );
}
