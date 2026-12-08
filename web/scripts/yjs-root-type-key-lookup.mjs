import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

// A bounded workaround for Yjs 13.6.33: writing an update names the root
// type of every struct that starts a top-level text (its first insert, with
// nothing beside it), and Yjs finds that name by walking the document's whole
// list of root types (findRootTypeKey) — a page keeps one per block's text, so
// a paste of 30,000 lines walked 30,000 of them for each of its 30,000 new
// texts: some 1.6 s of the paste's 4.6 s task in Chrome on a Mac, the screen
// and every key pressed meanwhile waiting it out (2026-12-08). Here a root
// type keeps the name the document gave it (Doc.get, the one place a root
// type is made or put in place of a placeholder), and the lookup answers from
// it when the document still holds that type under that name; otherwise it
// walks the list as upstream does. The name, and so every update, stays the
// same byte for byte. The build's copy only: the dev server's prebundled one
// stays upstream's, as it costs time only. Fail closed on a dependency
// change; remove when Yjs names root types without the walk.
const upstream = fileURLToPath(new URL('../node_modules/yjs/package.json', import.meta.url));
const sites = [
  // A root type made for a name the document did not hold.
  ['      const t = new TypeConstructor();\n      t._integrate(this, null);\n      return t\n    });',
    '      const t = new TypeConstructor();\n      t._integrate(this, null);\n      rootTypeNames.set(t, name);\n      return t\n    });'],
  // A typed root type put in place of the placeholder an update made for the name.
  ['        this.share.set(name, t);\n',
    '        this.share.set(name, t);\n        rootTypeNames.set(t, name);\n'],
  ['const findRootTypeKey = type => {\n  // @ts-ignore _y must be defined, otherwise unexpected case\n  for (const [key, value] of type.doc.share.entries()) {',
    'const findRootTypeKey = type => {\n  const named = rootTypeNames.get(type);\n  if (named !== undefined && type.doc.share.get(named) === type) return named\n'
      + '  // @ts-ignore _y must be defined, otherwise unexpected case\n  for (const [key, value] of type.doc.share.entries()) {'],
];
export function yjsRootTypeKeyLookup() {
  return {
    name: 'leafen-yjs-root-type-key-lookup', enforce: 'pre',
    transform(code, id) {
      if (!id.split('?')[0].replaceAll('\\', '/').endsWith('/yjs/dist/yjs.mjs')) return;
      if (JSON.parse(readFileSync(upstream, 'utf8')).version !== '13.6.33') throw new Error('Review the Yjs root type name lookup for this version.');
      let patched = code;
      for (const [before, after] of sites) {
        if (patched.split(before).length !== 2) throw new Error('Yjs\'s root type naming moved; review before building.');
        patched = patched.replace(before, after);
      }
      // Weakly held: a root type goes with its document.
      return { code: 'const rootTypeNames = new WeakMap();\n' + patched, map: null };
    },
  };
}
