export type DotFieldLight = { x: number; y: number; width: number; height: number };

const GRID = 9;
const MAX_RADIUS = 1.9;
const FAINTEST = 0.04;

/** How strongly a light shows at a point: brightest at its centre, with slow waves running through the falloff. */
function lightStrength(light: DotFieldLight, x: number, y: number, width: number, height: number) {
  const across = (x - light.x * width) / (light.width * Math.min(width, 1400));
  const down = (y - light.y * height) / (light.height * height);
  const falloff = Math.exp(-across * across - down * down);
  const wave = Math.sin(x * 0.009 + y * 0.016 + Math.sin(x * 0.006 - y * 0.004) * 2);
  return falloff * (0.35 + 0.65 * wave * wave);
}

function drawGlow(context: CanvasRenderingContext2D, light: DotFieldLight, width: number, height: number) {
  const x = light.x * width;
  const y = light.y * height;
  const radius = Math.min(light.width * Math.min(width, 1400) * 1.6, height / 2);
  const glow = context.createRadialGradient(x, y, 0, x, y, radius);
  glow.addColorStop(0, '#9e541c3d');
  glow.addColorStop(1, '#9e541c00');
  context.fillStyle = glow;
  context.fillRect(0, 0, width, height);
}

export function drawDotField(canvas: HTMLCanvasElement, lights: DotFieldLight[]) {
  const { width, height } = canvas.getBoundingClientRect();
  const context = canvas.getContext('2d');
  if (!context || width === 0 || height === 0) return;
  const ratio = Math.min(window.devicePixelRatio || 1, 2);
  canvas.width = Math.round(width * ratio);
  canvas.height = Math.round(height * ratio);
  context.scale(ratio, ratio);
  for (const light of lights) drawGlow(context, light, width, height);
  context.fillStyle = '#e6a65e';
  for (let y = GRID / 2; y < height; y += GRID) {
    for (let x = (width / 2) % GRID; x < width; x += GRID) {
      let strength = 0;
      for (const light of lights) strength = Math.max(strength, lightStrength(light, x, y, width, height));
      if (strength < FAINTEST) continue;
      context.globalAlpha = strength * 0.7;
      context.beginPath();
      context.arc(x, y, 0.45 + strength * (MAX_RADIUS - 0.45), 0, Math.PI * 2);
      context.fill();
    }
  }
  context.globalAlpha = 1;
}
