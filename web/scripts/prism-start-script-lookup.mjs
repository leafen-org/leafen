import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

// A bounded workaround for Prism 1.30.0: as it starts, Prism looks for the
// <script> element it runs in (util.currentScript), and a module has none,
// so it throws an Error and reads the error's stack to find its own file.
// Chrome numbers a stack's lines by reading every script on it once more,
// here the whole bundle Prism came in: the signed-in product's code took
// 210–230 ms to start on a slower device (Chrome's CPU at half speed), 160–170
// of them that second read, in one frame a press or a key made meanwhile
// waited out (2026-12-05; the code comes ahead on the sign-in screens, and
// with every start of the signed-in app or a public page). Nothing comes of
// the lookup in the build: no <script> element names the file Prism is
// bundled into, so it answers null, and Prism starts as it did, without the
// error. The build's copy only: the dev server's prebundled one stays
// upstream's, as it costs time only. Fail closed on a dependency change;
// remove when Prism stops looking up its script as it starts.
const upstream = fileURLToPath(new URL('../node_modules/prismjs/package.json', import.meta.url));
const lookup = '\tvar script = _.util.currentScript();\n';
export function prismStartScriptLookup() {
  return {
    name: 'leafen-prism-start-script-lookup', enforce: 'pre',
    transform(code, id) {
      if (!id.split('?')[0].replaceAll('\\', '/').endsWith('/prismjs/prism.js')) return;
      if (JSON.parse(readFileSync(upstream, 'utf8')).version !== '1.30.0') throw new Error('Review Prism\'s start-time script lookup for this version.');
      if (code.split(lookup).length !== 2) throw new Error('Prism\'s start-time script lookup moved; review before building.');
      return { code: code.replace(lookup, '\tvar script = null;\n'), map: null };
    },
  };
}
