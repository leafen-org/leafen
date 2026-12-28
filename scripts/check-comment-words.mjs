// A comment between tags is no comment: JSX draws whatever stands there, so
// `return <>` with a `//` line under it, or a `/* */` beside a tag, prints the
// developers' words on the screen. This check refuses text between tags that
// has a line starting as a comment does, in every screen: the documents', the
// messenger's, the drive's, the office's, the platform's and what they share.
// Put the comment before the tag that starts, or in braces: {/* … */}.
//
//   node scripts/check-comment-words.mjs [file]...
//
// Without files it reads every tracked .tsx and .jsx file, of Leafen's and
// of the messenger's, the drive's and the office's repositories
// (scripts/tracked-files.mjs).

import { readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { runDirectly } from './run-directly.mjs'
import { trackedFiles } from './tracked-files.mjs'

const productRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const ts = createRequire(join(productRoot, 'web/package.json'))('typescript')

const skippedFolders = new Set(['third_party', 'vendor', 'node_modules', 'dist', '.git'])
const comment = /^[^\S\n]*\/[/*]/mu

/** The 1-based lines of the text whose words between tags start as a comment. */
export function commentWords(name, text) {
  if (!/<\/?>|<[A-Za-z]/u.test(text)) return []
  const source = ts.createSourceFile(name, text, ts.ScriptTarget.Latest, false, ts.ScriptKind.TSX)
  const found = []
  const visit = (node) => {
    if (ts.isJsxText(node)) {
      const start = comment.exec(node.text)
      if (start) found.push(source.getLineAndCharacterOfPosition(node.pos + start.index).line + 1)
    }
    ts.forEachChild(node, visit)
  }
  visit(source)
  return found
}

if (runDirectly(import.meta.url)) {
  const asked = process.argv.slice(2)
  const files = asked.length > 0 ? asked : trackedFiles(skippedFolders)
    .filter((file) => /\.[jt]sx$/u.test(file) && !file.split('/').some((part) => skippedFolders.has(part)))
  const problems = files.flatMap((file) => commentWords(file, readFileSync(resolve(productRoot, file), 'utf8'))
    .map((line) => `${file}:${line}: this comment stands between tags, so the screen prints it; put it before the tag or in {/* */}`))
  if (files.length === 0) problems.push('no screen was read')
  if (problems.length > 0) {
    console.error(problems.join('\n'))
    process.exit(1)
  }
  console.log(`check-comment-words: no comment is drawn as words in ${files.length} files`)
}
