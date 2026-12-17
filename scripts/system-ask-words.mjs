// Why the apps ask the system for the device's location, camera and
// microphone, in each language Leafen speaks: the words the system shows under its own
// question, and in Settings under the app (desktopShell.json's systemAsk,
// translated with the rest of Leafen). An app bundle names the languages it
// speaks (CFBundleLocalizations: every catalog of web/src/locales), so the
// system draws what it puts in the app — WebKit's menus and questions, a file
// picker's choices — in the person's language too, and carries each
// language's words in <language>.lproj/InfoPlist.strings; a language without
// them says the English the Info.plist holds. scripts/package-desktop.mjs
// and scripts/mac-info-plist.mjs put them in the macOS app.
import { existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const product = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const locales = join(product, 'web', 'src', 'locales')

// The Info.plist keys each ask's words go under: the phones' camera scans a
// server's QR code; a computer's, and its microphone, are for the screen in
// use — the messenger's clips and huddles, an app allowed them.
export const systemAskKeys = {
  location: ['NSLocationWhenInUseUsageDescription', 'NSLocationUsageDescription'],
  camera: ['NSCameraUsageDescription'],
  computerCamera: ['NSCameraUsageDescription'],
  microphone: ['NSMicrophoneUsageDescription'],
}

/** The languages the app has a catalog for, every one of which it offers. */
export function bundleLanguages() {
  return readdirSync(locales, { withFileTypes: true }).filter((entry) => entry.isDirectory()).map((entry) => entry.name).sort()
}

/** A language's words for the asks, by ask; those its catalog lacks are left out. */
export function systemAskWords(language) {
  const file = join(locales, language, 'desktopShell.json')
  const words = existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')).systemAsk ?? {} : {}
  return Object.fromEntries(Object.keys(systemAskKeys).filter((ask) => typeof words[ask] === 'string' && words[ask] !== '')
    .map((ask) => [ask, words[ask]]))
}

const quoted = (text) => `"${text.replace(/\\/gu, '\\\\').replace(/"/gu, '\\"').replace(/\n/gu, '\\n')}"`

/**
 * Writes <language>.lproj/InfoPlist.strings into `resources` for each
 * language whose catalog has words for `asks`, with those it has.
 */
export function writeSystemAskStrings(resources, asks) {
  for (const language of bundleLanguages()) {
    const words = systemAskWords(language)
    const lines = asks.filter((ask) => words[ask]).flatMap((ask) => systemAskKeys[ask].map((key) => `${quoted(key)} = ${quoted(words[ask])};`))
    if (lines.length === 0) continue
    mkdirSync(join(resources, `${language}.lproj`), { recursive: true })
    writeFileSync(join(resources, `${language}.lproj`, 'InfoPlist.strings'), `${lines.join('\n')}\n`)
  }
}
