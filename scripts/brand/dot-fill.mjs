/** Fills an outline with rows of dots. The shipped bolts and the icon editor both use it. */

function round(value) {
  return Number(value.toFixed(3));
}

/** Where a row crosses an outline, from left to right. */
export function crossings(corners, y) {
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
