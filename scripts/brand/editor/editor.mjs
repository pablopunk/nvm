import { shapeDots } from '../dot-fill.mjs';
import {
  blankIcon,
  bounds,
  dotsFromArtwork,
  gridPoints,
  iconSvg,
  isIcon,
  newId,
  rasterize,
  round,
  smallestGap,
  snapToGrid,
} from './icon.mjs';
import {
  aimAtFirstCorner,
  aimLine,
  angleOf,
  layDots,
  lineDots,
  rememberAngle,
} from './lines.mjs';
import { presetIcons } from './presets.mjs';
import { renderPreviews } from './previews.mjs';

const STORE = 'nevermind-dotted-icons';
const SVG = 'http://www.w3.org/2000/svg';

function find(id) {
  return document.getElementById(id);
}

const canvas = find('canvas');
const state = loadState();
const history = { past: [], future: [] };
let picked = new Set();
let gesture = null;
let outline = null;
let frame = 0;

function freshState() {
  const icons = presetIcons();
  return {
    icons,
    current: icons[0].id,
    tool: 'draw',
    dot: 2.5,
    snap: true,
    mirror: false,
    reflow: false,
    look: { style: 'flat', color: '#f8af59', background: 'espresso' },
  };
}

function loadState() {
  try {
    const saved = JSON.parse(localStorage.getItem(STORE));
    if (saved?.icons?.length && saved.icons.every(isIcon))
      return { ...freshState(), ...saved };
  } catch {
    // Unreadable saves start over from the presets.
  }
  return freshState();
}

function icon() {
  return (
    state.icons.find((item) => item.id === state.current) ?? state.icons[0]
  );
}

function remember() {
  history.past.push(JSON.stringify(icon()));
  if (history.past.length > 200) history.past.shift();
  history.future = [];
}

function travel(from, to) {
  outline = null;
  const snapshot = from.pop();
  if (!snapshot) return;
  to.push(JSON.stringify(icon()));
  state.icons[state.icons.indexOf(icon())] = JSON.parse(snapshot);
  picked = new Set();
  schedule();
}

function undo() {
  travel(history.past, history.future);
}

function redo() {
  travel(history.future, history.past);
}

function openIcon(id) {
  outline = null;
  state.current = id;
  history.past = [];
  history.future = [];
  picked = new Set();
  schedule();
}

function addIcon(item) {
  state.icons.push(item);
  openIcon(item.id);
}

function shape(tag, attributes) {
  const node = document.createElementNS(SVG, tag);
  for (const [key, value] of Object.entries(attributes))
    node.setAttribute(key, value);
  return node;
}

function draftParts() {
  const line = gesture?.kind === 'line' ? gesture : null;
  if (!line && !outline) return [];
  const { box } = icon();
  const points = line
    ? [line.start, line.end]
    : [...outline.corners, ...(outline.next ? [outline.next] : [])];
  const d = points.map(({ x, y }, index) => `${index ? 'L' : 'M'}${x} ${y}`);
  const dots = line
    ? draftLine()
    : points.length > 2
      ? shapeDots(icon(), points, state.dot / 2)
      : [];
  return [
    ...dots.map(({ x, y, r }) =>
      shape('circle', { cx: x, cy: y, r, class: 'ghost-dot' }),
    ),
    shape('path', { d: d.join(''), class: 'guide' }),
    ...points.map(({ x, y }) =>
      shape('circle', { cx: x, cy: y, r: box / 100, class: 'corner' }),
    ),
  ];
}

function draftStatus() {
  const line = gesture?.kind === 'line' ? gesture : null;
  const from = line?.start ?? outline?.corners.at(-1);
  const to = line?.end ?? outline?.next;
  if (!from || !to) return '';
  const length = Math.hypot(to.x - from.x, to.y - from.y);
  const caught = (line ?? outline).angle === null ? '' : ' (matched)';
  return `${angleOf(from, to).toFixed(1)}°${caught} · ${length.toFixed(1)} units`;
}

function renderCanvas() {
  const current = icon();
  const { box } = current;
  canvas.setAttribute('viewBox', `0 0 ${box} ${box}`);
  canvas.classList.toggle('select', state.tool === 'select');
  const parts = gridPoints(current).map(({ x, y }) =>
    shape('circle', { cx: x, cy: y, r: box / 160, class: 'ghost' }),
  );
  const half = box / 2;
  parts.push(
    shape('path', {
      d: `M${half} 0V${box}M0 ${half}H${box}`,
      class: 'middle',
    }),
  );
  for (const dot of current.dots)
    parts.push(
      shape('circle', {
        cx: dot.x,
        cy: dot.y,
        r: dot.r,
        class: picked.has(dot) ? 'mark picked' : 'mark',
      }),
    );
  if (gesture?.marquee) {
    const { left, top, right, bottom } = gesture.marquee;
    parts.push(
      shape('rect', {
        x: left,
        y: top,
        width: right - left,
        height: bottom - top,
        class: 'marquee',
      }),
    );
  }
  parts.push(...draftParts());
  canvas.replaceChildren(...parts);
}

function renderStats() {
  const draft = draftStatus();
  if (draft) {
    find('stats').textContent = draft;
    return;
  }
  const { dots, box } = icon();
  const area = bounds(dots);
  if (!area) {
    find('stats').textContent = 'No dots yet.';
    return;
  }
  const atRetina = 32 / box;
  const smallest = Math.min(...dots.map((dot) => dot.r * 2)) * atRetina;
  const gap = smallestGap(dots) * atRetina;
  const gapText = Number.isFinite(gap)
    ? `, tightest gap ${gap.toFixed(1)} px`
    : '';
  const pickedText = picked.size ? ` · ${picked.size} selected` : '';
  find('stats').textContent =
    `${dots.length} dots · ${round(area.right - area.left)} × ${round(area.bottom - area.top)} units · at 16 pt 2x: smallest dot ${smallest.toFixed(1)} px${gapText}${pickedText}`;
}

function setRange(id, value) {
  const input = find(id);
  input.value = value;
  input.parentElement.querySelector('output').textContent = round(value);
}

function renderControls() {
  const current = icon();
  find('icons').replaceChildren(
    ...state.icons.map(
      (item) => new Option(item.name, item.id, false, item.id === current.id),
    ),
  );
  if (document.activeElement !== find('name'))
    find('name').value = current.name;
  find('gridx').max = current.box;
  find('gridy').max = current.box;
  setRange('dot', state.dot);
  setRange('pitch', current.grid.pitch);
  setRange('slant', current.grid.slant);
  setRange('gridx', current.grid.x);
  setRange('gridy', current.grid.y);
  setRange('box', current.box);
  for (const id of ['snap', 'mirror', 'reflow']) find(id).checked = state[id];
  find('color').value = state.look.color;
  find('background').value = state.look.background;
  find('undo').disabled = !history.past.length;
  find('redo').disabled = !history.future.length;
  for (const button of document.querySelectorAll('[data-tool]'))
    button.setAttribute(
      'aria-pressed',
      String(button.dataset.tool === state.tool),
    );
}

function render() {
  frame = 0;
  renderCanvas();
  renderStats();
  renderControls();
  renderPreviews(icon(), state.look, chooseStyle);
  localStorage.setItem(STORE, JSON.stringify(state));
}

function schedule() {
  frame ||= requestAnimationFrame(render);
}

function chooseStyle(style) {
  state.look.style = style;
  schedule();
}

function pointAt(event) {
  const point = new DOMPoint(event.clientX, event.clientY).matrixTransform(
    canvas.getScreenCTM().inverse(),
  );
  return { x: point.x, y: point.y };
}

function dotUnder({ x, y }, slack = 0) {
  return icon().dots.findLast(
    (dot) => Math.hypot(dot.x - x, dot.y - y) <= dot.r + slack,
  );
}

function mirrored(points) {
  const { box } = icon();
  if (!state.mirror) return points;
  return points.flatMap(({ x, y }) => [
    { x, y },
    { x: round(box - x), y },
  ]);
}

function placeDot(point) {
  const current = icon();
  const snapped = state.snap
    ? snapToGrid(current, point)
    : { x: round(point.x), y: round(point.y) };
  for (const { x, y } of mirrored([snapped])) {
    if (x < 0 || y < 0 || x > current.box || y > current.box) continue;
    const near = state.snap ? current.grid.pitch * 0.3 : state.dot / 2;
    const existing = current.dots.find(
      (dot) => Math.hypot(dot.x - x, dot.y - y) < near,
    );
    if (existing) existing.r = state.dot / 2;
    else current.dots.push({ x, y, r: state.dot / 2 });
  }
}

function eraseAt(point) {
  for (const spot of mirrored([point])) {
    const dot = dotUnder(spot, 0.2);
    if (dot) icon().dots.splice(icon().dots.indexOf(dot), 1);
  }
}

function draftLine() {
  const { start, end } = gesture;
  return lineDots(icon(), start, end, state.dot / 2, state.snap);
}

function aim(start, point, event) {
  return aimLine(icon(), start, point, {
    shift: event.shiftKey,
    alt: event.altKey,
  });
}

function beginLine(point) {
  const dot = dotUnder(point);
  let start = { x: round(point.x), y: round(point.y) };
  if (state.snap)
    start = dot ? { x: dot.x, y: dot.y } : snapToGrid(icon(), point);
  gesture = { kind: 'line', start, end: start, angle: null };
}

function stretchLine(point, event) {
  const aimed = aim(gesture.start, point, event);
  const free = aimed.angle === null && state.snap && !event.altKey;
  gesture.end = free ? snapToGrid(icon(), point) : aimed.point;
  gesture.angle = aimed.angle;
}

function mirrorDots(dots) {
  if (!state.mirror) return dots;
  const { box } = icon();
  const other = dots.map((dot) => ({ ...dot, x: round(box - dot.x) }));
  return [
    ...dots,
    ...other.filter((copy) =>
      dots.every((dot) => Math.hypot(dot.x - copy.x, dot.y - copy.y) > 0.5),
    ),
  ];
}

function finishLine() {
  const { start, end } = gesture;
  remember();
  layDots(icon(), mirrorDots(draftLine()));
  if (start.x !== end.x || start.y !== end.y) rememberAngle(icon(), start, end);
}

function closesOutline(point) {
  const first = outline?.corners[0];
  return (
    outline?.corners.length > 2 &&
    Math.hypot(point.x - first.x, point.y - first.y) < icon().box / 32
  );
}

function aimCorner(point, event) {
  const last = outline.corners.at(-1);
  if (closesOutline(point)) {
    outline.next = outline.corners[0];
    outline.angle = null;
    return;
  }
  let aimed = aim(last, point, event);
  if (outline.corners.length > 1)
    aimed = aimAtFirstCorner(icon(), last, aimed, outline.corners[0]);
  outline.next = aimed.point;
  outline.angle = aimed.angle;
}

function addCorner(point, event) {
  if (!outline) {
    const corner = { x: round(point.x), y: round(point.y) };
    outline = { corners: [corner], next: null, angle: null };
    return;
  }
  if (closesOutline(point)) {
    fillOutline();
    return;
  }
  aimCorner(point, event);
  const { next } = outline;
  const last = outline.corners.at(-1);
  if (Math.hypot(next.x - last.x, next.y - last.y) < 0.5) return;
  outline.corners.push(next);
  rememberAngle(icon(), last, next);
  outline.next = null;
}

function fillOutline() {
  const { corners } = outline;
  outline = null;
  if (corners.length < 3) return;
  remember();
  layDots(
    icon(),
    mirrorDots(shapeDots(icon(), corners, state.dot / 2)),
    corners,
  );
  corners.forEach(function rememberEdge(corner, index) {
    rememberAngle(icon(), corner, corners[(index + 1) % corners.length]);
  });
}

function chooseTool(tool) {
  state.tool = tool;
  outline = null;
  schedule();
}

function beginSelect(event, point) {
  const dot = dotUnder(point, 0.2);
  if (!dot) {
    if (!event.shiftKey) picked = new Set();
    gesture = { kind: 'marquee', start: point, kept: new Set(picked) };
    return;
  }
  if (event.shiftKey && picked.has(dot)) {
    picked.delete(dot);
    return;
  }
  if (!event.shiftKey && !picked.has(dot)) picked = new Set();
  picked.add(dot);
  gesture = {
    kind: 'move',
    start: point,
    anchor: { ...dot },
    before: JSON.stringify(icon()),
    from: new Map([...picked].map((item) => [item, { ...item }])),
  };
}

function moveSelection(point) {
  const { start, anchor, from } = gesture;
  if (!gesture.moved) {
    history.past.push(gesture.before);
    history.future = [];
    gesture.moved = true;
  }
  let target = {
    x: anchor.x + point.x - start.x,
    y: anchor.y + point.y - start.y,
  };
  if (state.snap) target = snapToGrid(icon(), target);
  for (const [dot, origin] of from) {
    dot.x = round(origin.x + target.x - anchor.x);
    dot.y = round(origin.y + target.y - anchor.y);
  }
}

function stretchMarquee(point) {
  const { start, kept } = gesture;
  const left = Math.min(start.x, point.x);
  const right = Math.max(start.x, point.x);
  const top = Math.min(start.y, point.y);
  const bottom = Math.max(start.y, point.y);
  gesture.marquee = { left, top, right, bottom };
  picked = new Set(kept);
  for (const dot of icon().dots)
    if (dot.x >= left && dot.x <= right && dot.y >= top && dot.y <= bottom)
      picked.add(dot);
}

function strokeTo(point) {
  const last = gesture.last ?? point;
  const steps = Math.max(
    1,
    Math.ceil(Math.hypot(point.x - last.x, point.y - last.y) / 0.5),
  );
  for (let step = 1; step <= steps; step++) {
    const spot = {
      x: last.x + ((point.x - last.x) * step) / steps,
      y: last.y + ((point.y - last.y) * step) / steps,
    };
    if (gesture.kind === 'erase') eraseAt(spot);
    else placeDot(spot);
  }
  gesture.last = point;
}

canvas.addEventListener('pointerdown', function beginGesture(event) {
  if (event.button === 1) return;
  event.preventDefault();
  document.activeElement?.blur();
  canvas.setPointerCapture(event.pointerId);
  const point = pointAt(event);
  const erasing = event.button === 2 || state.tool === 'erase';
  if (state.tool === 'select' && !erasing) beginSelect(event, point);
  else if (state.tool === 'line' && !erasing) beginLine(point);
  else if (state.tool === 'shape' && !erasing) addCorner(point, event);
  else {
    remember();
    picked = new Set();
    gesture = { kind: erasing ? 'erase' : 'draw' };
    strokeTo(point);
  }
  schedule();
});

canvas.addEventListener('pointermove', function continueGesture(event) {
  const point = pointAt(event);
  if (outline && !gesture) {
    aimCorner(point, event);
    schedule();
  }
  if (!gesture) return;
  if (gesture.kind === 'move') moveSelection(point);
  else if (gesture.kind === 'line') stretchLine(point, event);
  else if (gesture.kind === 'marquee') stretchMarquee(point);
  else strokeTo(point);
  schedule();
});

function endGesture() {
  gesture = null;
  schedule();
}

canvas.addEventListener('pointerup', function finishGesture() {
  if (gesture?.kind === 'line') finishLine();
  endGesture();
});
canvas.addEventListener('pointercancel', endGesture);
canvas.addEventListener('contextmenu', (event) => event.preventDefault());

function changePicked(change) {
  if (!picked.size) return;
  remember();
  for (const dot of picked) change(dot);
  schedule();
}

function deletePicked() {
  if (!picked.size) return;
  remember();
  icon().dots = icon().dots.filter((dot) => !picked.has(dot));
  picked = new Set();
  schedule();
}

const nudges = {
  ArrowLeft: [-1, 0],
  ArrowRight: [1, 0],
  ArrowUp: [0, -1],
  ArrowDown: [0, 1],
};
const toolKeys = { b: 'draw', l: 'line', s: 'shape', e: 'erase', v: 'select' };

window.addEventListener('keydown', function handleKey(event) {
  if (event.target.matches('input, select')) return;
  if (event.target.matches('button') && event.key === 'Enter' && !outline)
    return;
  const key = event.key.toLowerCase();
  if (event.metaKey || event.ctrlKey) {
    if (key === 'z') event.shiftKey ? redo() : undo();
    else if (key === 'a') {
      state.tool = 'select';
      picked = new Set(icon().dots);
      schedule();
    } else return;
  } else if (toolKeys[key]) {
    chooseTool(toolKeys[key]);
  } else if (nudges[event.key] && picked.size) {
    const [dx, dy] = nudges[event.key];
    const step = event.shiftKey ? 1 : 0.1;
    changePicked(function nudge(dot) {
      dot.x = round(dot.x + dx * step);
      dot.y = round(dot.y + dy * step);
    });
  } else if (key === '[' || key === ']') {
    changePicked(function resize(dot) {
      dot.r = round(Math.max(0.2, dot.r + (key === ']' ? 0.05 : -0.05)));
    });
  } else if (key === 'delete' || key === 'backspace') deletePicked();
  else if (key === 'enter' && outline) {
    fillOutline();
    schedule();
  } else if (key === 'escape') {
    outline = null;
    gesture = null;
    picked = new Set();
    schedule();
  } else return;
  event.preventDefault();
});

function onClick(id, action) {
  find(id).addEventListener('click', action);
}

/** Runs `change` on every drag step, with one undo entry per drag. */
function onRange(id, change) {
  let dragging = false;
  find(id).addEventListener('input', function changeRange(event) {
    if (!dragging) remember();
    dragging = true;
    change(Number(event.target.value));
    schedule();
  });
  find(id).addEventListener('change', function endRange() {
    dragging = false;
  });
}

find('dot').addEventListener('input', function changeDotSize(event) {
  state.dot = Number(event.target.value);
  schedule();
});
find('dot').addEventListener('change', function resizePicked() {
  changePicked(function resize(dot) {
    dot.r = state.dot / 2;
  });
});

function changeGrid(key, value) {
  const { grid, dots } = icon();
  const old = { ...grid };
  grid[key] = value;
  if (!state.reflow) return;
  for (const dot of dots) {
    const row = (dot.y - old.y) / old.pitch;
    const column = (dot.x - old.x - old.slant * row) / old.pitch;
    dot.x = round(grid.x + grid.slant * row + column * grid.pitch);
    dot.y = round(grid.y + row * grid.pitch);
    dot.r = round((dot.r * grid.pitch) / old.pitch);
  }
}

onRange('pitch', (value) => changeGrid('pitch', value));
onRange('slant', (value) => changeGrid('slant', value));
onRange('gridx', (value) => changeGrid('x', value));
onRange('gridy', (value) => changeGrid('y', value));
onRange('box', function changeBox(value) {
  icon().box = value;
});

for (const id of ['snap', 'mirror', 'reflow'])
  find(id).addEventListener('change', function toggle(event) {
    state[id] = event.target.checked;
    schedule();
  });

for (const button of document.querySelectorAll('[data-tool]'))
  button.addEventListener('click', () => chooseTool(button.dataset.tool));

/** Moves and scales the dots and their grid together, so snapping still lines up. */
function transform(scale, dx, dy) {
  const { dots, grid } = icon();
  remember();
  for (const dot of dots) {
    dot.x = round(dot.x * scale + dx);
    dot.y = round(dot.y * scale + dy);
    dot.r = round(dot.r * scale);
  }
  grid.x = round(grid.x * scale + dx);
  grid.y = round(grid.y * scale + dy);
  grid.pitch = round(grid.pitch * scale);
  grid.slant = round(grid.slant * scale);
  schedule();
}

function centerDots(scale) {
  const { dots, box } = icon();
  const area = bounds(dots);
  if (!area) return;
  transform(
    scale,
    box / 2 - ((area.left + area.right) / 2) * scale,
    box / 2 - ((area.top + area.bottom) / 2) * scale,
  );
}

onClick('undo', undo);
onClick('redo', redo);
onClick('center', () => centerDots(1));
onClick('fit', function fitDots() {
  const { dots, box } = icon();
  const area = bounds(dots);
  if (!area) return;
  const longest = Math.max(area.right - area.left, area.bottom - area.top);
  centerDots((box * 0.92) / longest);
});
onClick('clear', function clearDots() {
  remember();
  icon().dots = [];
  picked = new Set();
  schedule();
});
onClick('new', () => addIcon(blankIcon()));
onClick('duplicate', function duplicateIcon() {
  const copy = structuredClone(icon());
  addIcon({ ...copy, id: newId(), name: `${copy.name} copy` });
});
onClick('delete', function deleteIcon() {
  const gone = icon();
  const ok = window.confirm(`Delete “${gone.name}”?`);
  if (!ok) return;
  state.icons = state.icons.filter((item) => item !== gone);
  if (!state.icons.length) state.icons = presetIcons();
  openIcon(state.icons[0].id);
});
/** Brings back the original bolts. Changed ones stay under another name, and emptied ones are replaced. */
onClick('restore', function restoreBolts() {
  const originals = presetIcons();
  const kept = state.icons.filter(function keepChanged(item) {
    const original = originals.find(({ name }) => name === item.name);
    if (!original) return true;
    const changed =
      JSON.stringify({ ...item, id: '' }) !==
      JSON.stringify({ ...original, id: '' });
    if (!changed || !item.dots.length) return false;
    item.name = `${item.name} (edited)`;
    return true;
  });
  state.icons = [...originals, ...kept];
  openIcon(originals[0].id);
});
find('icons').addEventListener('change', (event) =>
  openIcon(event.target.value),
);
find('name').addEventListener('input', function renameIcon(event) {
  icon().name = event.target.value;
  schedule();
});
find('color').addEventListener('input', function changeColor(event) {
  state.look.color = event.target.value;
  schedule();
});
find('background').addEventListener('change', function changeBackground(event) {
  state.look.background = event.target.value;
  schedule();
});

function currentSvg(size) {
  const { style, color } = state.look;
  return iconSvg(icon(), style, size ? color : exportColor(), size);
}

/** Flat exports take the color of wherever they are used, like the app's own marks. */
function exportColor() {
  return state.look.style === 'flat' ? 'currentColor' : state.look.color;
}

function download(blob, extension) {
  const link = document.createElement('a');
  const slug = icon()
    .name.toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '');
  link.href = URL.createObjectURL(blob);
  link.download = `${slug || 'icon'}.${extension}`;
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}

onClick('copy-svg', async function copySvg(event) {
  const button = event.currentTarget;
  try {
    await navigator.clipboard.writeText(currentSvg());
    button.textContent = 'Copied';
  } catch {
    button.textContent = 'Copy failed';
  }
  setTimeout(function resetLabel() {
    button.textContent = 'Copy SVG';
  }, 1200);
});
onClick('save-svg', () =>
  download(new Blob([currentSvg()], { type: 'image/svg+xml' }), 'svg'),
);
onClick('save-png', async function savePng() {
  const drawn = await rasterize(currentSvg(1024), 1024);
  drawn.toBlob((blob) => download(blob, 'png'));
});
onClick('save-json', () =>
  download(
    new Blob([JSON.stringify(icon(), null, 2)], { type: 'application/json' }),
    'json',
  ),
);
onClick('import', () => find('file').click());

async function importFile(file) {
  const name = file.name.replace(/\.[^.]+$/, '');
  if (file.name.endsWith('.json')) {
    const item = JSON.parse(await file.text());
    if (!isIcon(item)) throw new Error('Not a dotted icon');
    addIcon({ ...item, id: newId() });
    return;
  }
  const { box, grid } = icon();
  const draft = { ...blankIcon(), name, box, grid: { ...grid } };
  draft.dots = await dotsFromArtwork(file, draft, state.dot / 2);
  addIcon(draft);
}

find('file').addEventListener('change', async function chooseFile(event) {
  const [file] = event.target.files;
  event.target.value = '';
  if (!file) return;
  try {
    await importFile(file);
  } catch {
    find('stats').textContent = `Could not import ${file.name}.`;
  }
});

render();
