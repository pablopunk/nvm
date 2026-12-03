/** The dot bolt's geometry. docs/branding.md holds the measurements; every drawn bolt comes from here. */
import { shapeDots } from './dot-fill.mjs';

const DOT = 2.5;
/** How far each edge moves sideways per unit down, measured on the glass bolt. */
const LEFT_EDGE = 22 / 34;
const RIGHT_EDGES = 19 / 21;
const TAIL_EDGE = 5 / 22;
/** Where the glass bolt's outline turns, as shares of its height. */
const NOTCH = 25 / 65;
const SHOULDER = 39 / 65;
const TOP_WIDTH = 0.432;
const TAIL_START = 20.5 / 65;
/** The glass tip is rounded; here it is wide enough for one whole dot. */
const TIP_WIDTH = 1.75;

function boltOutline(box) {
  const height = box - DOT;
  const notch = NOTCH * height;
  const shoulder = SHOULDER * height;
  const shoulderLeft = -LEFT_EDGE * shoulder;
  const tailLeft = shoulderLeft + TAIL_START * height;
  const tip = tailLeft - TAIL_EDGE * (height - shoulder);
  const corners = [
    [0, 0],
    [TOP_WIDTH * height, 0],
    [TOP_WIDTH * height - RIGHT_EDGES * notch, notch],
    [tip + TIP_WIDTH + RIGHT_EDGES * (height - notch), notch],
    [tip + TIP_WIDTH, height],
    [tip, height],
    [tailLeft, shoulder],
    [shoulderLeft, shoulder],
  ];
  const xs = corners.map(([x]) => x);
  const shift = (box - Math.min(...xs) - Math.max(...xs)) / 2;
  return corners.map(([x, y]) => ({ x: x + shift, y: y + DOT / 2 }));
}

function buildBolt(box) {
  const grid = { pitch: 3, slant: -3 * LEFT_EDGE, x: 0, y: DOT };
  return { box, dots: shapeDots({ grid }, boltOutline(box), DOT / 2) };
}

export const dotBolt = buildBolt(32);

/** The bolt for sizes where the full grid blurs: the same outline with fewer, larger dots. */
export const smallDotBolt = buildBolt(26);

function round(value) {
  return Number(value.toFixed(3));
}

export function boltPath(bolt) {
  return bolt.dots
    .map(function circlePath({ x, y, r }) {
      const radius = round(r);
      return `M${round(x - r)} ${round(y)}a${radius} ${radius} 0 1 0 ${round(2 * r)} 0a${radius} ${radius} 0 1 0 ${round(-2 * r)} 0z`;
    })
    .join('');
}

export function boltSvg(bolt) {
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${bolt.box} ${bolt.box}"><path fill="currentColor" d="${boltPath(bolt)}"/></svg>\n`;
}
