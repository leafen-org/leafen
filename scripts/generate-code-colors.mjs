import fs from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'
import vm from 'node:vm'
import { fileURLToPath } from 'node:url'

// The grammars and colors an export colors its code with, taken from the
// editor's own: the Prism grammar each language's blocks are read by
// (web/src/components/editor/codeHighlightPrismGrammars.ts, what it takes
// out of Bash's and its formula language with it) and the light theme's
// rules (codeTheme.css). The server reads code by them itself
// (internal/app/code_colors.go), so an exported file holds its colors, with
// Prism's license, and asks nothing of outside. Each language's grammar is
// read from a Prism that has loaded that language alone, as a page with one
// code block has. --check fails when the copy differs from the editor's;
// --write makes it again.

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const editor = path.join(root, 'web/src/components/editor')
const output = path.join(root, 'internal/app/code_colors.generated.json')

const mode = process.argv[2]
if (mode !== '--check' && mode !== '--write') throw new Error('Usage: node scripts/generate-code-colors.mjs --check|--write')

const { rolldown } = createRequire(path.join(root, 'web/package.json'))('rolldown')
const built = await (await rolldown({ input: path.join(editor, 'codeHighlightPrismGrammars.ts'), logLevel: 'silent' }))
  .generate({ format: 'cjs', codeSplitting: false })
const code = built.output.map((part) => part.code ?? '').join('\n')

/** The editor's grammar for a language, from a Prism of its own. */
async function grammarOf(language) {
  const context = vm.createContext({ module: { exports: {} }, exports: {}, console })
  context.exports = context.module.exports
  vm.runInContext(`globalThis.global = globalThis; globalThis.self = globalThis;${code}`, context)
  const { loadedPrismGrammar, loadPrismGrammar, prismGrammarId } = context.module.exports
  const id = prismGrammarId(language)
  if (!id) return null
  await loadPrismGrammar(id)
  const grammar = loadedPrismGrammar(id)
  if (!grammar) throw new Error(`Prism has no grammar "${id}"`)
  return grammar
}

/**
 * A grammar as the server reads it, a list of the grammars it is made of, its own first: each
 * token's name with its patterns, in the order Prism tries them. A grammar's "rest" is a part of it.
 */
function written(top) {
  const grammars = [], places = new Map()
  const place = (grammar) => {
    if (places.has(grammar)) return places.get(grammar)
    const index = grammars.push(null) - 1
    places.set(grammar, index)
    const tokens = new Map()
    for (const from of [grammar, grammar.rest ?? {}]) {
      for (const name in from) if (name !== 'rest') tokens.set(name, from[name])
    }
    grammars[index] = [...tokens].filter(([, value]) => value).map(([name, value]) => [name, ...[value].flat().map(pattern)])
    return index
  }
  const isRegExp = (value) => Object.prototype.toString.call(value) === '[object RegExp]'
  const pattern = (value) => {
    const { pattern: expression, lookbehind, greedy, alias, inside } = isRegExp(value) ? { pattern: value } : value
    const flags = expression.flags.replace('g', '')
    if (/[^ims]/u.test(flags)) throw new Error(`The server reads no pattern with the flags "${flags}": ${expression}`)
    return {
      p: expression.source, ...(flags ? { f: flags } : {}), ...(lookbehind ? { l: true } : {}), ...(greedy ? { g: true } : {}),
      ...(alias?.length ? { a: [alias].flat() } : {}), ...(inside ? { i: place(inside) } : {}),
    }
  }
  place(top)
  return grammars
}

/** The light theme's rules as an exported document has them: its code blocks are ".code", their <code> ".language-…". */
function lightRules() {
  const theme = fs.readFileSync(path.join(editor, 'codeTheme.css'), 'utf8').replace(/\/\*[\s\S]*?\*\//gu, '')
  const rules = [...theme.matchAll(/([^{}]+)\{([^{}]*)\}/gu)].map(([, selectors, body]) => [selectors.trim(), body.trim()])
    .filter(([selectors]) => !selectors.includes('[data-theme="dark"] ') || selectors.includes(':not('))
  return rules.map(([selectors, body]) => `${selectors.split(/,\s*(?![^(]*\))/u).map((selector) => selector.replace(':root:not([data-theme="dark"]) ', '')
    .replace('.code-highlight:is(.language-css)', '.code .language-css').replace('.code-highlight', '.code')).join(',')
    .replace(/,\s+/gu, ',')}{${body.replace(/\s*\n\s*/gu, '').replace(/:\s+/gu, ':').replace(/;$/u, '')}}`).join('\n')
}

const languages = JSON.parse(fs.readFileSync(path.join(root, 'contracts/code-languages.json'), 'utf8')).languages.map(([value]) => value)
const texts = new Map(), named = {}
for (const language of languages) {
  const grammar = await grammarOf(language)
  if (!grammar) continue
  // Two languages of one grammar share it.
  const text = JSON.stringify(written(grammar))
  if (!texts.has(text)) texts.set(text, language)
  named[language] = texts.get(text)
}
const css = lightRules()
const license = fs.readFileSync(path.join(root, 'web/node_modules/prismjs/LICENSE'), 'utf8').trim()
// The names the rules tell apart: a piece carries no other in an export.
const colored = [...new Set([...css.matchAll(/\.([a-z][\w-]*)/gu)].map(([, name]) => name))].filter((name) => !['code', 'token', 'language-css'].includes(name)).sort()
const text = `{"languages":${JSON.stringify(named)},\n"license":${JSON.stringify(license)},\n"css":${JSON.stringify(css)},\n"colored":${JSON.stringify(colored)},\n"grammars":{\n${
  [...texts].map(([grammars, language]) => `${JSON.stringify(language)}:${grammars}`).join(',\n')}\n}}\n`

if (mode === '--write') {
  fs.writeFileSync(output, text)
  console.log(`Code colors written: ${languages.length} languages, ${texts.size} grammars, ${text.length} characters.`)
} else if (!fs.existsSync(output) || fs.readFileSync(output, 'utf8') !== text) {
  console.error("The export's code colors are stale. Run: node scripts/generate-code-colors.mjs --write")
  process.exit(1)
} else {
  console.log(`Code colors verified: ${texts.size} grammars.`)
}
