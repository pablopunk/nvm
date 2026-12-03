/* Runs in the headless browser generate.mjs starts. It draws the raster brand art on canvases. */
/* global BOLTS */

const GLASS_BOLT = new Path2D(
  'M51 18L75 18Q78 18 76 22L57 43L75 43Q79 43 76 47L44 81Q41 84 42 79L47 57L27 57Q24 57 26 54L48 20Q49 18 51 18Z',
);

function makeCanvas(width, height) {
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  return canvas;
}

function gradient(context, points, stops) {
  const fill = context.createLinearGradient(...points);
  for (const [at, color] of stops) fill.addColorStop(at, color);
  return fill;
}

function circle(context, x, y, radius) {
  context.beginPath();
  context.arc(x, y, radius, 0, 2 * Math.PI);
  context.fill();
}

function paintGlassBolt(context) {
  context.fillStyle = gradient(
    context,
    [37, 20, 70, 76],
    [
      [0, '#ffd688'],
      [0.31, '#965424'],
      [0.53, '#754019'],
      [0.72, '#b16e32'],
      [1, '#f8af59'],
    ],
  );
  context.fill(GLASS_BOLT);
  context.save();
  context.clip(GLASS_BOLT);
  context.fillStyle = '#ffdf9a';
  for (let y = 12; y < 89; y += 1.52) {
    for (let x = 17; x < 81; x += 1.52) {
      context.globalAlpha = 0.15 + 0.5 * Math.sin(x * 0.12 + y * 0.14) ** 2;
      circle(context, x, y, 0.44);
    }
  }
  context.restore();
  context.strokeStyle = gradient(
    context,
    [28, 22, 75, 73],
    [
      [0, '#fff7d3'],
      [0.4, '#ffe7a4'],
      [0.67, '#a56534'],
      [1, '#ffd48c'],
    ],
  );
  context.lineWidth = 1.6;
  context.stroke(GLASS_BOLT);
  // A soft inner light along the edges gives the glass its thickness.
  context.save();
  context.clip(GLASS_BOLT);
  context.strokeStyle = gradient(
    context,
    [28, 22, 75, 73],
    [
      [0, '#fff1c466'],
      [0.5, '#ffcf8326'],
      [1, '#ffcf8355'],
    ],
  );
  context.lineWidth = 5;
  context.stroke(GLASS_BOLT);
  context.restore();
}

function paintCornerDots(context) {
  context.fillStyle = '#edd0a3';
  for (let y = 5; y < 97; y += 3.75) {
    for (let x = 5; x < 97; x += 3.75) {
      const distance = Math.min(
        Math.hypot(x - 9, y - 10),
        Math.hypot(x - 91, y - 90),
      );
      const strength = Math.max(0, 1 - distance / 39);
      if (strength === 0) continue;
      context.globalAlpha = 0.57 * strength ** 1.4;
      circle(context, x, y, 0.26 + 0.67 * strength);
    }
  }
  context.globalAlpha = 1;
}

function paintBackGlow(context) {
  const glow = context.createRadialGradient(52, 50, 0, 52, 50, 44);
  glow.addColorStop(0, '#b5651f70');
  glow.addColorStop(0.5, '#75431c38');
  glow.addColorStop(1, '#75431c00');
  context.fillStyle = glow;
  context.fillRect(0, 0, 100, 100);
}

/** The glass tile. A rounded tile has transparent corners; a square one lets the platform mask it. */
function appIcon(size, rounded) {
  // Drawn large and scaled down, so the fine dots average instead of aliasing at small sizes.
  const large = makeCanvas(1024, 1024);
  const context = large.getContext('2d');
  context.scale(10.24, 10.24);
  if (rounded) {
    context.beginPath();
    context.roundRect(0, 0, 100, 100, 23);
    context.clip();
  }
  context.fillStyle = gradient(
    context,
    [4, 0, 85, 100],
    [
      [0, '#6c4a33'],
      [0.22, '#382219'],
      [0.65, '#21160f'],
      [1, '#4e2f1e'],
    ],
  );
  context.fillRect(0, 0, 100, 100);
  context.fillStyle = gradient(
    context,
    [0, 0, 0, 88],
    [
      [0, '#ffdea758'],
      [0.18, '#ffdea711'],
      [1, '#ffdea700'],
    ],
  );
  context.fillRect(0, 0, 100, 100);
  paintBackGlow(context);
  context.save();
  context.beginPath();
  context.roundRect(1.4, 1.4, 97.2, 97.2, 21.8);
  context.clip();
  paintCornerDots(context);
  context.restore();
  context.beginPath();
  context.roundRect(0.8, 0.8, 98.4, 98.4, 22.3);
  context.strokeStyle = gradient(
    context,
    [6, 0, 92, 100],
    [
      [0, '#ffdfb4b0'],
      [0.36, '#aa785271'],
      [0.64, '#ac75422a'],
      [1, '#e6a96990'],
    ],
  );
  context.lineWidth = 1.2;
  context.stroke();
  paintGlassBolt(context);
  let current = large;
  while (current.width > size) {
    const next = makeCanvas(
      Math.max(size, current.width / 2),
      Math.max(size, current.width / 2),
    );
    const scaled = next.getContext('2d');
    scaled.imageSmoothingQuality = 'high';
    scaled.drawImage(current, 0, 0, next.width, next.height);
    current = next;
  }
  return current;
}

/** The gold of the other gold menu bar styles. */
const MENU_BAR_GOLD = '#f5b400';

function menuBarBolt(size, color) {
  const canvas = makeCanvas(size, size);
  const context = canvas.getContext('2d');
  context.scale(size / BOLTS.full.box, size / BOLTS.full.box);
  context.fillStyle = color;
  for (const { x, y, r } of BOLTS.full.dots) circle(context, x, y, r);
  return canvas;
}

function socialPreview() {
  const canvas = makeCanvas(1200, 630);
  const context = canvas.getContext('2d');
  context.fillStyle = '#000';
  context.fillRect(0, 0, 1200, 630);
  for (const [cx, cy] of [
    [90, 560],
    [1110, 70],
  ]) {
    const glow = context.createRadialGradient(cx, cy, 0, cx, cy, 520);
    glow.addColorStop(0, '#9e541c55');
    glow.addColorStop(1, '#9e541c00');
    context.fillStyle = glow;
    context.fillRect(0, 0, 1200, 630);
    context.fillStyle = '#e6a65e';
    for (let y = 6; y < 630; y += 9) {
      for (let x = 6; x < 1200; x += 9) {
        const falloff = Math.max(
          0,
          1 - Math.hypot(x - cx, (y - cy) * 1.15) / 460,
        );
        if (falloff === 0) continue;
        const wave =
          0.45 +
          0.55 * Math.sin(x * 0.012 + y * 0.02 + Math.sin(x * 0.008) * 2) ** 2;
        const weight = falloff * wave;
        context.globalAlpha = weight * 0.8;
        circle(context, x, y, 0.5 + weight * 2);
      }
    }
    context.globalAlpha = 1;
  }
  const wordmark = document.querySelector('img');
  const width = 860;
  const height = (width * wordmark.height) / wordmark.width;
  context.globalCompositeOperation = 'screen';
  context.drawImage(
    wordmark,
    (1200 - width) / 2,
    (630 - height) / 2,
    width,
    height,
  );
  return canvas;
}

function drawEverything() {
  const art = {
    appIcon: appIcon(1024, true),
    ...Object.fromEntries(
      [32, 64, 128, 256, 512, 1024].map((size) => [
        `mac${size}`,
        appIcon(size, false),
      ]),
    ),
    menuBarAppIcon: appIcon(32, true),
    webIcon: appIcon(512, true),
    demoAppIcon: appIcon(96, true),
    favicon: appIcon(64, true),
    favicon32: appIcon(32, true),
    favicon16: appIcon(16, true),
    menuBarBlack: menuBarBolt(32, '#000'),
    menuBarWhite: menuBarBolt(32, '#fff'),
    menuBarGold: menuBarBolt(32, MENU_BAR_GOLD),
    social: socialPreview(),
  };
  const output = document.createElement('pre');
  output.id = 'art';
  output.textContent = JSON.stringify(
    Object.fromEntries(
      Object.entries(art).map(([name, canvas]) => [
        name,
        canvas.toDataURL(name === 'demoAppIcon' ? 'image/webp' : 'image/png'),
      ]),
    ),
  );
  document.body.append(output);
}

window.addEventListener('load', drawEverything);
