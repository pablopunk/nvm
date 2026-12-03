// Serves the dotted icon editor on this machine only: `node scripts/brand/editor/serve.mjs [port]`.
import { readFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import path from 'node:path';

const port = Number(process.argv[2] ?? 4178);
const brand = path.resolve(import.meta.dirname, '..');
const pages = {
  '/': ['editor/index.html', 'text/html'],
  '/editor/editor.css': ['editor/editor.css', 'text/css'],
  '/editor/editor.mjs': ['editor/editor.mjs', 'text/javascript'],
  '/editor/icon.mjs': ['editor/icon.mjs', 'text/javascript'],
  '/editor/line-bolt.mjs': ['editor/line-bolt.mjs', 'text/javascript'],
  '/editor/presets.mjs': ['editor/presets.mjs', 'text/javascript'],
  '/editor/lines.mjs': ['editor/lines.mjs', 'text/javascript'],
  '/editor/previews.mjs': ['editor/previews.mjs', 'text/javascript'],
  '/dot-bolt.mjs': ['dot-bolt.mjs', 'text/javascript'],
};

createServer(async function servePage(request, response) {
  const page = pages[request.url.split('?')[0]];
  if (!page) {
    response.writeHead(404).end();
    return;
  }
  try {
    const content = await readFile(path.join(brand, page[0]));
    response
      .writeHead(200, {
        'content-type': `${page[1]}; charset=utf-8`,
        'cache-control': 'no-store',
      })
      .end(content);
  } catch {
    response.writeHead(500).end();
  }
}).listen(port, '127.0.0.1', function announce() {
  console.log(`Dotted icon editor: http://localhost:${port}`);
});
