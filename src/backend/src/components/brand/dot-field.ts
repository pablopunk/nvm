export type DotFieldLight = { x: number; y: number; width: number; height: number };

type Dot = { x: number; y: number; falloff: number };

const GRID = 9;
const MIN_RADIUS = 0.45;
const MAX_RADIUS = 1.9;
const FAINTEST = 0.04;
const SHADES = 12;
const FRAME_MS = 1000 / 30;
/** Radians per second of the waves' drift: one swell takes about fifteen seconds to pass. */
const DRIFT = 0.2;

/** How strongly a light shows at a point: brightest at its centre. */
function lightFalloff(light: DotFieldLight, x: number, y: number, width: number, height: number) {
  const across = (x - light.x * width) / (light.width * Math.min(width, 1400));
  const down = (y - light.y * height) / (light.height * height);
  return Math.exp(-across * across - down * down);
}

/** The slow swell running through the dots, at a time in seconds. */
function swell(x: number, y: number, seconds: number) {
  const phase = seconds * DRIFT;
  const wave = Math.sin(x * 0.009 + y * 0.016 + Math.sin(x * 0.006 - y * 0.004 + phase * 0.7) * 2 - phase);
  return 0.35 + 0.65 * wave * wave;
}

function litDots(lights: DotFieldLight[], width: number, height: number) {
  const dots: Dot[] = [];
  for (let y = GRID / 2; y < height; y += GRID) {
    for (let x = (width / 2) % GRID; x < width; x += GRID) {
      const falloff = Math.max(...lights.map((light) => lightFalloff(light, x, y, width, height)));
      if (falloff >= FAINTEST) dots.push({ x, y, falloff });
    }
  }
  return dots;
}

function drawDots(context: CanvasRenderingContext2D, dots: Dot[], seconds: number) {
  // One path per shade keeps a frame to a few fills, however many dots there are.
  const shades = Array.from({ length: SHADES + 1 }, () => new Path2D());
  for (const { x, y, falloff } of dots) {
    const strength = falloff * swell(x, y, seconds);
    if (strength < FAINTEST) continue;
    const radius = MIN_RADIUS + strength * (MAX_RADIUS - MIN_RADIUS);
    const shade = shades[Math.ceil(strength * SHADES)];
    shade.moveTo(x + radius, y);
    shade.arc(x, y, radius, 0, Math.PI * 2);
  }
  context.fillStyle = '#e6a65e';
  shades.forEach(function fillShade(shade, index) {
    context.globalAlpha = (index / SHADES) * 0.7;
    context.fill(shade);
  });
  context.globalAlpha = 1;
}

/** The warm light behind the dots, which stays still. */
function paintGlow(canvas: HTMLCanvasElement, lights: DotFieldLight[], width: number, height: number) {
  const glows = lights.map(function glowOf(light) {
    const radius = Math.min(light.width * Math.min(width, 1400) * 1.6, height / 2);
    return `radial-gradient(circle ${radius}px at ${light.x * 100}% ${light.y * 100}%, #9e541c3d, #9e541c00)`;
  });
  canvas.style.background = glows.join(', ');
}

/** Keeps the canvas drawn: the swell drifts while the field is on screen, and stays still for reduced motion. */
export function animateDotField(canvas: HTMLCanvasElement, lights: DotFieldLight[]) {
  const context = canvas.getContext('2d');
  if (!context) return;
  const painter = context;
  const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');
  let dots: Dot[] = [];
  let size = { width: 0, height: 0 };
  let onScreen = false;
  let frame = 0;
  let seconds = 0;
  let last = 0;

  function draw() {
    painter.clearRect(0, 0, size.width, size.height);
    drawDots(painter, dots, seconds);
  }

  function step(now: number) {
    frame = requestAnimationFrame(step);
    if (now - last < FRAME_MS - 1) return;
    // A long gap is a pause (a hidden tab or a scroll away), so the swell resumes where it stopped.
    if (now - last < 1000) seconds += (now - last) / 1000;
    last = now;
    draw();
  }

  function startOrStop() {
    cancelAnimationFrame(frame);
    if (onScreen && !reducedMotion.matches) frame = requestAnimationFrame(step);
  }

  function resize() {
    size = { width: canvas.clientWidth, height: canvas.clientHeight };
    const ratio = Math.min(window.devicePixelRatio || 1, 2);
    canvas.width = Math.round(size.width * ratio);
    canvas.height = Math.round(size.height * ratio);
    painter.scale(ratio, ratio);
    dots = litDots(lights, size.width, size.height);
    paintGlow(canvas, lights, size.width, size.height);
    draw();
  }

  new ResizeObserver(resize).observe(canvas);
  new IntersectionObserver(function trackVisibility(entries) {
    onScreen = entries[entries.length - 1].isIntersecting;
    startOrStop();
  }).observe(canvas);
  reducedMotion.addEventListener('change', startOrStop);
}
