import { iconSvg, rasterize, STYLES } from './icon.mjs';

const SIZES = [12, 13, 16, 18, 21, 24, 32, 48, 64, 128];
const PIXEL_SIZES = [12, 16, 18, 21];
const SCENES = [
  { name: 'Menu bar, dark', kind: 'bar', back: '#26242b', color: '#ffffff' },
  { name: 'Menu bar, light', kind: 'bar', back: '#eceaf0', color: '#000000' },
  { name: 'Palette, dark', kind: 'row', back: '#1c1713', color: '#f8af59' },
  { name: 'Palette, light', kind: 'row', back: '#faf7f2', color: '#a35b16' },
];

const backgrounds = {
  espresso: { back: '#20170f', front: '#fff3df' },
  black: { back: '#000000', front: '#ffffff' },
  white: { back: '#ffffff', front: '#201a14' },
  amber: {
    back: 'radial-gradient(circle at 60% 40%, #75431c, #20170f 75%)',
    front: '#fff3df',
  },
};

function element(tag, className, text) {
  const node = document.createElement(tag);
  node.className = className;
  if (text) node.textContent = text;
  return node;
}

function drawing(svg) {
  const node = element('span', 'drawing');
  node.innerHTML = svg;
  return node;
}

function sizeTile(icon, look, size) {
  const tile = element('figure', 'tile');
  tile.append(
    drawing(iconSvg(icon, look.style, look.color, size)),
    element('figcaption', '', String(size)),
  );
  return tile;
}

function styleTile(icon, look, style, choose) {
  const tile = element('button', 'style-tile');
  tile.type = 'button';
  tile.setAttribute('aria-pressed', String(style === look.style));
  tile.append(
    drawing(iconSvg(icon, style, look.color, 72)),
    element('span', '', style),
  );
  tile.addEventListener('click', function chooseStyle() {
    choose(style);
  });
  return tile;
}

function scene(icon, style, { name, kind, back, color }) {
  const wrap = element('figure', 'scene-wrap');
  const box = element('div', `scene ${kind}`);
  box.style.background = back;
  box.style.color = color === '#ffffff' || kind === 'bar' ? color : '';
  if (kind === 'row')
    box.style.color = back === '#faf7f2' ? '#2a211a' : '#f3ece4';
  const art = iconSvg(icon, style, color, kind === 'bar' ? 16 : 21);
  if (kind === 'bar')
    box.append(
      element('span', 'spacer'),
      drawing(art),
      element('span', '', 'Thu 11:49'),
    );
  else box.append(drawing(art), element('span', '', 'Search Nevermind…'));
  wrap.append(box, element('figcaption', '', name));
  return wrap;
}

let newestPixelPass = 0;

async function renderPixels(root, icon, look) {
  const pass = ++newestPixelPass;
  const tiles = await Promise.all(
    [1, 2].flatMap(function density(scale) {
      return PIXEL_SIZES.map(async function pixelTile(size) {
        const svg = iconSvg(icon, look.style, look.color, size * scale);
        const canvas = await rasterize(svg, size * scale);
        canvas.className = 'pixels';
        const tile = element('figure', 'tile');
        tile.append(
          canvas,
          element('figcaption', '', `${size} pt at ${scale}x`),
        );
        return tile;
      });
    }),
  );
  if (pass === newestPixelPass) root.replaceChildren(...tiles);
}

export function renderPreviews(icon, look, choose) {
  const stage = document.querySelector('#previews');
  const { back, front } = backgrounds[look.background];
  stage.style.setProperty('--stage', back);
  stage.style.setProperty('--on-stage', front);
  document
    .querySelector('#styles')
    .replaceChildren(
      ...STYLES.map((style) => styleTile(icon, look, style, choose)),
    );
  document
    .querySelector('#sizes')
    .replaceChildren(...SIZES.map((size) => sizeTile(icon, look, size)));
  document
    .querySelector('#scenes')
    .replaceChildren(...SCENES.map((item) => scene(icon, look.style, item)));
  return renderPixels(document.querySelector('#pixels'), icon, look);
}
