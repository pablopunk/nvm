// Writes every Lucide icon of the lucide-react package the backend installs as one gzipped JSON map of name to SVG,
// which internal/design embeds so the palette can draw any Lucide name an extension uses.
// usage: mise exec -- node src/native/scripts/lucide/generate.mjs
import { readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { gzipSync } from 'node:zlib';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '..', '..', '..', '..');
const iconsDir = join(root, 'src', 'backend', 'node_modules', 'lucide-react', 'dist', 'esm', 'icons');
const out = join(root, 'src', 'native', 'internal', 'design', 'lucide_all.json.gz');
const header = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">';

function element([tag, attrs]) {
  const parts = Object.entries(attrs)
    .filter(([name]) => name !== 'key')
    .map(([name, value]) => `${name}="${value}"`);
  return `<${tag} ${parts.join(' ')}/>`;
}

// An older name is a file that re-exports the icon it was renamed to; it draws that icon.
const icons = {};
const aliases = {};
for (const file of readdirSync(iconsDir).filter((f) => f.endsWith('.mjs')).sort()) {
  const name = file.replace(/\.mjs$/, '');
  const { __iconData: data } = await import(join(iconsDir, file));
  if (data?.name && Array.isArray(data.node)) {
    icons[name] = header + data.node.map(element).join('') + '</svg>';
    continue;
  }
  const target = readFileSync(join(iconsDir, file), 'utf8').match(/export \{ default \} from '\.\/(.+)\.mjs'/);
  if (target) aliases[name] = target[1];
}
for (const [name, target] of Object.entries(aliases)) {
  if (icons[target]) icons[name] = icons[target];
}
const json = JSON.stringify(icons, Object.keys(icons).sort());
writeFileSync(out, gzipSync(Buffer.from(json), { level: 9, mtime: 0 }));
console.log(`${Object.keys(icons).length} icons, ${json.length} bytes of JSON`);
