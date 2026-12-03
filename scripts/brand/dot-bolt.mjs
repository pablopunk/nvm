/** The dot bolt's geometry. docs/branding.md holds the measurements; every drawn bolt comes from here. */

const PITCH = 3;
const DOT = 2.5;
const GAP = PITCH - DOT;
const SLANT = 2;
const SMALLEST_PARTIAL_DOT = 0.9;

function fillRow(left, width, y) {
  const whole = Math.floor((width + GAP + 0.01) / PITCH);
  const rest = width - whole * PITCH;
  const partial = rest >= SMALLEST_PARTIAL_DOT;
  // Spare width too small for a dot goes on the left, so the right edge stays exact.
  const shift = partial ? 0 : Math.max(0, width - (whole * PITCH - GAP));
  const dots = Array.from({ length: whole }, function wholeDot(_, index) {
    return { x: left + shift + DOT / 2 + index * PITCH, y, r: DOT / 2 };
  });
  if (partial) dots.push({ x: left + width - rest / 2, y, r: rest / 2 });
  return dots;
}

function rowWidth(count) {
  return count * PITCH - GAP;
}

function buildBolt({ box, left, upper, middle, tail }) {
  const rows = upper.rows + middle.rows + tail.rows;
  const top = (box - (rows * PITCH - GAP)) / 2 + DOT / 2;
  const dots = [];
  for (let row = 0; row < rows; row++) {
    const y = top + row * PITCH;
    const bodyLeft = left - SLANT * row;
    if (row < upper.rows) {
      dots.push(...fillRow(bodyLeft, rowWidth(upper.dots), y));
    } else if (row < upper.rows + middle.rows) {
      dots.push(...fillRow(bodyLeft, rowWidth(middle.dots), y));
    } else {
      const step = row - upper.rows - middle.rows;
      const width = tail.width - tail.taper * step;
      dots.push(...fillRow(bodyLeft + rowWidth(middle.dots) - width, width, y));
    }
  }
  return { box, dots };
}

export const dotBolt = buildBolt({
  box: 32,
  left: 15.25,
  upper: { rows: 4, dots: 4 },
  middle: { rows: 2, dots: 6 },
  tail: { rows: 4, width: 7.1, taper: 1.4 },
});

/** The bolt for sizes where the full grid blurs: the same slant and proportions with fewer, larger dots. */
export const smallDotBolt = buildBolt({
  box: 26,
  left: 12.75,
  upper: { rows: 3, dots: 3 },
  middle: { rows: 2, dots: 5 },
  tail: { rows: 3, width: 5.5, taper: 1.4 },
});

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
