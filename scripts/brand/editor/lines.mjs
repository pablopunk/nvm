import { round, snapToGrid } from './icon.mjs';

const ANGLE_REACH = 5;
const CORNER_REACH = 0.8;

/** Lines have no direction, so angles run from 0 up to 180. 0 is flat, and 90 is upright. */
export function angleOf(a, b) {
  const degrees = (Math.atan2(a.y - b.y, b.x - a.x) * 180) / Math.PI;
  return (degrees + 360) % 180;
}

function angleGap(a, b) {
  const gap = Math.abs(a - b) % 180;
  return Math.min(gap, 180 - gap);
}

export function knownAngles({ grid, angles = [] }) {
  const slant = angleOf({ x: 0, y: 0 }, { x: grid.slant, y: grid.pitch });
  return [...angles, slant, 0, 45, 90, 135];
}

export function rememberAngle(icon, a, b) {
  const angle = round(angleOf(a, b));
  if (knownAngles(icon).some((known) => angleGap(known, angle) < 0.3)) return;
  icon.angles = [angle, ...(icon.angles ?? [])].slice(0, 8);
}

function direction(angle) {
  const radians = (angle * Math.PI) / 180;
  return { x: Math.cos(radians), y: -Math.sin(radians) };
}

/** Pulls the end onto a known angle when it is close to one. Shift always takes the closest; Alt takes none. */
export function aimLine(icon, start, point, { shift, alt }) {
  if (alt || Math.hypot(point.x - start.x, point.y - start.y) < 0.5)
    return { point, angle: null };
  const angle = angleOf(start, point);
  const [closest] = knownAngles(icon).toSorted(
    (a, b) => angleGap(a, angle) - angleGap(b, angle),
  );
  if (!shift && angleGap(closest, angle) > ANGLE_REACH)
    return { point, angle: null };
  const way = direction(closest);
  const length = (point.x - start.x) * way.x + (point.y - start.y) * way.y;
  return {
    point: { x: start.x + way.x * length, y: start.y + way.y * length },
    angle: closest,
  };
}

/** Slides a corner along its edge to where the edge back to the first corner also has a known angle. */
export function aimAtFirstCorner(icon, start, aimed, first) {
  if (aimed.angle === null) return aimed;
  const way = direction(aimed.angle);
  for (const angle of knownAngles(icon)) {
    const back = direction(angle);
    const cross = way.x * back.y - way.y * back.x;
    if (Math.abs(cross) < 0.01) continue;
    const length =
      ((first.x - start.x) * back.y - (first.y - start.y) * back.x) / cross;
    const point = { x: start.x + way.x * length, y: start.y + way.y * length };
    const away = Math.hypot(point.x - aimed.point.x, point.y - aimed.point.y);
    const fromFirst = Math.hypot(point.x - first.x, point.y - first.y);
    if (away < CORNER_REACH && fromFirst > 1) return { ...aimed, point };
  }
  return aimed;
}

function evenPoints(start, end, spacing) {
  const length = Math.hypot(end.x - start.x, end.y - start.y);
  const count = Math.floor(length / spacing + 0.5);
  return Array.from({ length: count + 1 }, function pointAt(_, index) {
    const share = length ? (index * spacing) / length : 0;
    return {
      x: start.x + (end.x - start.x) * share,
      y: start.y + (end.y - start.y) * share,
    };
  });
}

/** Steep lines put one dot on every grid row they cross, so they stay part of the grid; others space dots evenly. */
export function lineDots(icon, start, end, radius, snap) {
  const { pitch } = icon.grid;
  const height = Math.abs(end.y - start.y);
  const steep = height >= Math.abs(end.x - start.x) && height >= pitch / 2;
  let points;
  if (snap && steep) {
    const first = snapToGrid(icon, start).y;
    const rows = Math.round((end.y - first) / pitch);
    const slope = (end.x - start.x) / (end.y - start.y);
    points = Array.from({ length: Math.abs(rows) + 1 }, function row(_, index) {
      const y = first + Math.sign(rows) * index * pitch;
      return { x: start.x + (y - start.y) * slope, y };
    });
  } else points = evenPoints(start, end, pitch);
  return points.map(({ x, y }) => ({ x: round(x), y: round(y), r: radius }));
}

function crossings(corners, y) {
  return corners
    .flatMap(function crossing(a, index) {
      const b = corners[(index + 1) % corners.length];
      if (a.y <= y === b.y <= y) return [];
      return [a.x + ((y - a.y) * (b.x - a.x)) / (b.y - a.y)];
    })
    .toSorted((a, b) => a - b);
}

/** Runs dots from edge to edge, so both stay straight, shrinking them a little when the row is tight. */
function fillSpan(left, right, y, pitch, dot) {
  const width = right - left;
  const gap = pitch - dot;
  const count = Math.max(1, Math.round((width + gap) / pitch));
  const size = Math.min(dot, (width + gap) / count - gap);
  if (size < dot * 0.36) return [];
  const step = count > 1 ? (width - size) / (count - 1) : 0;
  const first = left + (count > 1 ? size : width) / 2;
  return Array.from({ length: count }, function spanDot(_, index) {
    return { x: first + index * step, y, r: size / 2 };
  });
}

/** Fills an outline row by row, from its left edge to its right one. */
export function shapeDots({ grid }, corners, radius) {
  const ys = corners.map(({ y }) => y);
  const top = Math.min(...ys);
  const bottom = Math.max(...ys);
  const dots = [];
  let row = Math.ceil((top - grid.y) / grid.pitch);
  for (; grid.y + row * grid.pitch <= bottom; row++) {
    const y = grid.y + row * grid.pitch;
    const edges = crossings(corners, y);
    for (let index = 0; index + 1 < edges.length; index += 2)
      dots.push(
        ...fillSpan(edges[index], edges[index + 1], y, grid.pitch, radius * 2),
      );
  }
  return dots.map(({ x, y, r }) => ({ x: round(x), y: round(y), r: round(r) }));
}

/** Adds dots, replacing the ones they land on. A line laid near an uneven edge straightens it. */
export function layDots(icon, dots, corners) {
  const reach = icon.grid.pitch * 0.5;
  icon.dots = icon.dots.filter(function keepDot(old) {
    const covered = dots.some(
      (dot) => Math.hypot(dot.x - old.x, dot.y - old.y) < reach,
    );
    if (covered || !corners) return !covered;
    return crossings(corners, old.y).filter((x) => x < old.x).length % 2 === 0;
  });
  icon.dots.push(...dots);
}
