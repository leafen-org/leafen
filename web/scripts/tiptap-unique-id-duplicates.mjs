import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { createHash } from 'node:crypto';

// A bounded workaround for Tiptap's UniqueID 3.35.0: after each change it
// looks for ids that came twice among the blocks the change made, and it
// counted them over all of those blocks again for every one of them, so a
// paste's cost grew with the square of its lines (2026-12-06: 3,000
// paragraphs pasted, about half of the paste's 1.1 s at CPU ×2 went there;
// a Windows app's paste took 2.7–4.8 s). The ids that came twice are counted
// once and counted again only after the change renamed one of them (a line
// split from an empty one); which blocks get new ids is upstream's, as is
// everything else. The build's copy only: the dev server's prebundled one
// stays upstream's, as it costs time only. Fail closed on a dependency
// change; remove when upstream counts them once.
const upstream = fileURLToPath(new URL('../node_modules/@tiptap/extension-unique-id/package.json', import.meta.url));
const head = 'const newIds = newNodes.map(({ node }) => node.attrs[attributeName]).filter((id) => id !== null);';
const tail = 'if (!tr.steps.length) return;';
const signature = '8feda10659966ed1b7ae2fb40ce7c58691501f6518e2b342588d4ab9319e0efb';
const edits = [
  [head, `${head}\n\t\t\t\t\tlet duplicates = null;`],
  ['\t\t\t\t\t\t\tnewIds[i] = generatedId;\n', '\t\t\t\t\t\t\tnewIds[i] = generatedId;\n\t\t\t\t\t\t\tduplicates = null;\n'],
  ['\t\t\t\t\t\tconst duplicatedNewIds = findDuplicates(newIds);\n', ''],
  ['\t\t\t\t\t\tif (deleted && duplicatedNewIds.includes(id)) tr.setNodeMarkup(pos, void 0, {\n',
    '\t\t\t\t\t\tif (deleted && (duplicates ??= new Set(findDuplicates(newIds))).has(id)) tr.setNodeMarkup(pos, void 0, {\n'],
];
export function tiptapUniqueIdDuplicates() {
  return {
    name: 'leafen-tiptap-unique-id-duplicates', enforce: 'pre',
    transform(code, id) {
      if (!id.split('?')[0].replaceAll('\\', '/').endsWith('/@tiptap/extension-unique-id/dist/index.js')) return;
      if (JSON.parse(readFileSync(upstream, 'utf8')).version !== '3.35.0') throw new Error('Review the Tiptap UniqueID duplicate count for this version.');
      const start = code.indexOf(head);
      const end = code.indexOf(tail, start);
      if (start < 0 || end < 0 || code.indexOf(head, start + 1) >= 0
        || createHash('sha256').update(code.slice(start, end)).digest('hex') !== signature)
        throw new Error('Tiptap UniqueID changed; review before building.');
      let region = code.slice(start, end);
      for (const [from, to] of edits) {
        if (region.split(from).length !== 2) throw new Error('Tiptap UniqueID moved; review before building.');
        region = region.replace(from, to);
      }
      return { code: code.slice(0, start) + region + code.slice(end), map: null };
    },
  };
}
