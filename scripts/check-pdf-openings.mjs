#!/usr/bin/env node

// pdf.js draws some PDFs only with files it is told where to find: the tables
// of the letters of Korean, Japanese and Chinese fonts that carry none of
// their own, and what unpacks some pictures. A place that opened a PDF without
// saying so drew every Korean word of one saved on a Mac as a blank, while the
// other screens drew them.
//
// So the screens open every PDF in one place, shared-web/src/pdfPages.ts,
// which says it for all, and this check refuses a getDocument( call anywhere
// else in them. The two pages below run in a frame with no origin and take no
// module of the screens'; each says where those files are itself.

import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { appEngines, serviceScreens } from './app-repositories.mjs'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const OPENS = 'shared-web/src/pdfPages.ts'
const FRAMES = ['internal/app/documentpreview/preview.js', 'internal/app/builtinapps/document-viewer/ui/app.js']
const SAID = ['cMapUrl', 'wasmUrl', 'iccUrl']
const folders = ['web/src', 'shared-web/src', ...serviceScreens.map((screens) => `${screens}/src`),
  'internal/app/documentpreview', 'internal/app/builtinapps', ...appEngines]

function* sources(folder) {
  for (const entry of readdirSync(join(root, folder), { withFileTypes: true })) {
    const path = `${folder}/${entry.name}`
    if (entry.isDirectory()) {
      // Others' code, kept as it came.
      if (entry.name !== 'vendor' && entry.name !== 'node_modules' && entry.name !== 'dist') yield* sources(path)
    } else if (/\.(?:[cm]?js|tsx?)$/u.test(entry.name)) yield path
  }
}

const problems = []
const opening = new Set()
for (const folder of folders) {
  for (const path of sources(folder)) {
    const text = readFileSync(join(root, path), 'utf8')
    if (!/\bgetDocument\s*\(/u.test(text)) continue
    opening.add(path)
    if (path !== OPENS && !FRAMES.includes(path)) problems.push(`${path} opens a PDF itself: open it with openPdf (${OPENS})`)
  }
}
for (const path of [OPENS, ...FRAMES]) {
  if (!opening.has(path)) problems.push(`${path} opens no PDF any more: take it out of check-pdf-openings.mjs`)
  const text = readFileSync(join(root, path), 'utf8')
  for (const name of SAID) if (!text.includes(name)) problems.push(`${path} doesn't tell pdf.js its ${name}`)
}
if (problems.length > 0) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log('Every PDF is opened with the files pdf.js reads for some of them.')
