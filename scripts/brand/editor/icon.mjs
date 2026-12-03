import { boltPath, dotBolt, smallDotBolt } from '../dot-bolt.mjs';

export const STYLES = ['flat', 'gradient', 'glow', 'glass', 'fade', 'halftone'];

export function round(value) {
  return Number(value.toFixed(3));
}

export function newId() {
  return Math.random().toString(36).slice(2);
}

export function blankIcon() {
  return {
    id: newId(),
    name: 'New icon',
    box: 32,
    grid: { pitch: 3, slant: 0, x: 2.5, y: 2.5 },
    dots: [],
  };
}

function presetBolt(name, bolt) {
  const [first] = bolt.dots;
  return {
    id: newId(),
    name,
    box: bolt.box,
    grid: { pitch: 3, slant: -2, x: first.x, y: first.y },
    dots: bolt.dots.map(function copyDot(dot) {
      return { ...dot };
    }),
  };
}

export function presetIcons() {
  return [
    presetBolt('Dot bolt', dotBolt),
    presetBolt('Dot bolt (small)', smallDotBolt),
  ];
}

/** Whether a saved value has the shape the editor needs, so a bad import is refused whole. */
export function isIcon(value) {
  const grid = value?.grid;
  return (
    typeof value?.name === 'string' &&
    value.box > 0 &&
    grid?.pitch > 0 &&
    [grid.slant, grid.x, grid.y].every(Number.isFinite) &&
    Array.isArray(value.dots) &&
    value.dots.every(function isDot(dot) {
      return Number.isFinite(dot?.x) && Number.isFinite(dot?.y) && dot.r > 0;
    })
  );
}

export function gridPoints({ box, grid }) {
  const points = [];
  const firstRow = Math.ceil(-grid.y / grid.pitch);
  for (let row = firstRow; grid.y + row * grid.pitch <= box; row++) {
    const start = grid.x + grid.slant * row;
    const firstColumn = Math.ceil(-start / grid.pitch);
    for (
      let column = firstColumn;
      start + column * grid.pitch <= box;
      column++
    ) {
      points.push({
        x: round(start + column * grid.pitch),
        y: round(grid.y + row * grid.pitch),
      });
    }
  }
  return points;
}

export function snapToGrid({ grid }, { x, y }) {
  const row = Math.round((y - grid.y) / grid.pitch);
  const start = grid.x + grid.slant * row;
  const column = Math.round((x - start) / grid.pitch);
  return {
    x: round(start + column * grid.pitch),
    y: round(grid.y + row * grid.pitch),
  };
}

export function bounds(dots) {
  if (!dots.length) return null;
  const left = Math.min(...dots.map((dot) => dot.x - dot.r));
  const right = Math.max(...dots.map((dot) => dot.x + dot.r));
  const top = Math.min(...dots.map((dot) => dot.y - dot.r));
  const bottom = Math.max(...dots.map((dot) => dot.y + dot.r));
  return { left, right, top, bottom };
}

export function smallestGap(dots) {
  let gap = Infinity;
  dots.forEach(function compare(a, index) {
    for (const b of dots.slice(index + 1))
      gap = Math.min(gap, Math.hypot(a.x - b.x, a.y - b.y) - a.r - b.r);
  });
  return gap;
}

function diagonalPosition(dot, box) {
  return Math.min(1, Math.max(0, (dot.x + dot.y) / (2 * box)));
}

function styledDots(icon, style) {
  return icon.dots.map(function styleDot(dot) {
    const at = diagonalPosition(dot, icon.box);
    if (style === 'fade') return { ...dot, opacity: round(1 - 0.85 * at) };
    if (style === 'halftone') return { ...dot, r: dot.r * (1.1 - 0.75 * at) };
    return dot;
  });
}

function circles(dots, fill) {
  return dots
    .map(function circle({ x, y, r, opacity }) {
      const alpha = opacity === undefined ? '' : ` opacity="${opacity}"`;
      return `<circle cx="${round(x)}" cy="${round(y)}" r="${round(r)}" fill="${fill}"${alpha}/>`;
    })
    .join('');
}

let nextSvg = 0;

/** The icon as an SVG string. `size` sets width and height; without it the SVG only has a viewBox. */
export function iconSvg(icon, style, color, size) {
  const { box } = icon;
  const id = `dots${nextSvg++}`;
  const dimensions = size ? ` width="${size}" height="${size}"` : '';
  const open = `<svg xmlns="http://www.w3.org/2000/svg"${dimensions} viewBox="0 0 ${box} ${box}">`;
  const dots = styledDots(icon, style);
  if (style === 'flat')
    return `${open}<path fill="${color}" d="${boltPath(icon)}"/></svg>`;
  if (style === 'gradient')
    return `${open}<defs><linearGradient id="${id}" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="0" y2="${box}"><stop stop-color="#FFF7D3"/><stop offset=".45" stop-color="${color}"/><stop offset="1" stop-color="${color}" stop-opacity=".55"/></linearGradient></defs>${circles(dots, `url(#${id})`)}</svg>`;
  if (style === 'glow')
    return `${open}<defs><filter id="${id}" filterUnits="userSpaceOnUse" x="${-box / 2}" y="${-box / 2}" width="${box * 2}" height="${box * 2}"><feGaussianBlur stdDeviation="${round(box / 16)}"/></filter></defs><g filter="url(#${id})">${circles(dots, color)}</g>${circles(dots, color)}</svg>`;
  if (style === 'glass')
    return `${open}<defs><radialGradient id="${id}" cx=".35" cy=".25" r=".85"><stop stop-color="#FFF7D3"/><stop offset=".4" stop-color="${color}"/><stop offset="1" stop-color="${color}" stop-opacity=".4"/></radialGradient></defs>${circles(dots, `url(#${id})`)}</svg>`;
  return `${open}${circles(dots, color)}</svg>`;
}

/** Draws the SVG at exactly `pixels` square, so previews show the pixels a display of that density gets. */
export async function rasterize(svg, pixels) {
  const image = new Image();
  image.src = `data:image/svg+xml,${encodeURIComponent(svg)}`;
  await image.decode();
  const canvas = document.createElement('canvas');
  canvas.width = pixels;
  canvas.height = pixels;
  canvas.getContext('2d').drawImage(image, 0, 0, pixels, pixels);
  return canvas;
}

/** Fills the icon's grid with dots sized by how much of each cell the artwork's alpha covers. */
export async function dotsFromArtwork(file, icon, radius) {
  const url = URL.createObjectURL(file);
  try {
    const image = new Image();
    image.src = url;
    await image.decode();
    const side = 512;
    const canvas = document.createElement('canvas');
    canvas.width = side;
    canvas.height = side;
    const context = canvas.getContext('2d', { willReadFrequently: true });
    const width = image.naturalWidth || side;
    const height = image.naturalHeight || side;
    const scale = side / Math.max(width, height);
    context.drawImage(
      image,
      (side - width * scale) / 2,
      (side - height * scale) / 2,
      width * scale,
      height * scale,
    );
    const pixels = context.getImageData(0, 0, side, side).data;
    return sampleCoverage(pixels, side, icon, radius);
  } finally {
    URL.revokeObjectURL(url);
  }
}

function sampleCoverage(pixels, side, icon, radius) {
  const perUnit = side / icon.box;
  const half = icon.grid.pitch / 2;
  return gridPoints(icon).flatMap(function dotAt({ x, y }) {
    let covered = 0;
    let total = 0;
    for (let dy = -half; dy <= half; dy += half / 5) {
      for (let dx = -half; dx <= half; dx += half / 5) {
        const column = Math.floor((x + dx) * perUnit);
        const row = Math.floor((y + dy) * perUnit);
        total++;
        if (column < 0 || row < 0 || column >= side || row >= side) continue;
        covered += pixels[(row * side + column) * 4 + 3] / 255;
      }
    }
    const share = covered / total;
    if (share < 0.2) return [];
    return [{ x, y, r: round(radius * Math.min(1, Math.sqrt(share * 1.2))) }];
  });
}
