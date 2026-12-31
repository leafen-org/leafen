// The data and the fonts Leafen's screens carry beside software, as the
// third-party notices list them (scripts/generate-third-party-notices.mjs):
// each entry a name, saying what it is and where it is kept, and its
// license text.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const text = (path) => readFileSync(path, 'utf8').replace(/\r\n/g, '\n').trim()
const listed = (names) => names.length < 2 ? names.join('') : `${names.slice(0, -1).join(', ')} and ${names.at(-1)}`

// The data the screens carry beside software: the emoji picker's names and
// search words (generate-emoji-catalog.mjs, generate-emoji-names.mjs; the
// messenger's emoji and their Korean names, generate-emoji.mjs and
// generate-emoji-ko.mjs of leafen-messenger/messenger-web/scripts) and the
// time zone lists' city names (generate-zone-city-names.mjs), how the
// languages some browsers lack write a date and a number
// (generate-language-writing.mjs), how the server writes a date in each
// language (generate-date-words.mjs), and the
// messenger's selfie segmenter model (its camera backgrounds). The emoji
// packages are installed at the versions the catalog was written from; CLDR's
// are read only to write their tables, their licenses kept in vendor-licenses,
// and the messenger's Korean emoji names' in the table they are in, which is
// of a release of its own.
export function bundledData(web) {
  const installed = (name) => {
    const root = join(web, 'node_modules', name)
    return { version: JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')).version, license: text(join(root, 'LICENSE')) }
  }
  const emojibase = installed('emojibase-data')
  const iamcal = installed('emoji-datasource')
  const emojilib = installed('emojilib')
  const cities = JSON.parse(readFileSync(join(web, '../shared-web/src/zoneCities/manifest.json'), 'utf8')).source.split('@')[1]
  const names = JSON.parse(readFileSync(join(web, '../shared-web/src/emojiNames/manifest.json'), 'utf8')).cldr.split(' ')[1]
  const messengerKorean = 'leafen-messenger/messenger-web/src/emoji.ko.generated.json'
  return [
    { name: `Unicode CLDR cldr-annotations-full and cldr-annotations-derived-full ${names} (https://github.com/unicode-org/cldr-json: emoji names and search words, in shared-web/src/emojiNames)`, text: text(join(web, `vendor-licenses/cldr-annotations-full-${names}.LICENSE`)) },
    { name: `Unicode CLDR cldr-annotations-full and cldr-annotations-derived-full, Korean (https://github.com/unicode-org/cldr-json: the messenger's Korean emoji names and search words, in ${messengerKorean})`,
      text: JSON.parse(readFileSync(join(web, '..', messengerKorean), 'utf8')).license.trim() },
    { name: `emojibase-data ${emojibase.version} (emoji names and search words)`, text: emojibase.license },
    { name: `emoji-datasource ${iamcal.version} (https://github.com/iamcal/emoji-data: the emoji picker's English names and short names, in shared-web/src/emojiCatalog.generated.json, and the messenger's emoji, names and short names, in leafen-messenger/messenger-web/src/emoji.generated.json)`, text: iamcal.license },
    { name: `emojilib ${emojilib.version} (https://github.com/muan/emojilib: the emoji picker's English search words, in shared-web/src/emojiCatalog.generated.json)`, text: emojilib.license },
    { name: 'MediaPipe selfie segmenter, float16 (https://storage.googleapis.com/mediapipe-models/image_segmenter/selfie_segmenter/float16/latest/selfie_segmenter.tflite: the model that finds the person on a camera, for a background blurred or replaced, in leafen-messenger/messenger-web/src/huddle/selfie_segmenter.tflite)',
      text: text(join(web, '../leafen-messenger/messenger-web/vendor-licenses/selfie-segmenter.LICENSE')) },
    { name: `Unicode CLDR cldr-dates-full ${cities} (https://github.com/unicode-org/cldr-json: the time zone lists' city names, in shared-web/src/zoneCities and the English, Korean, Arabic and Hebrew web/src/locales/<language>/timeZones.json)`,
      text: text(join(web, `vendor-licenses/cldr-dates-full-${cities}.LICENSE`)) },
    { name: `Unicode ${JSON.parse(readFileSync(join(web, '../shared-web/src/languageWriting/manifest.json'), 'utf8')).source} (https://cldr.unicode.org, as ICU has it: how nine languages write dates, times, lists and numbers, in shared-web/src/languageWriting, and how every language writes a date, in internal/datewords)`,
      text: text(join(web, `vendor-licenses/cldr-dates-full-${cities}.LICENSE`)) },
  ]
}

// The documents' own faces, the serif and the monospace, which a build that
// shows no document leaves out (web/scripts/carried-parts.mjs).
const documentFace = (id) => /^(?:serif|mono)(?:-|$)/u.test(id)

// The faces the web clients draw text in (web/scripts/vendor-typography-fonts.mjs
// keeps them as published, in web/public/fonts/leafen, each license in
// web/public/fonts/licenses), which the server serves to every app on it at
// /fonts/leafen/: each license with the faces it covers. A build without the
// documents' own faces (documentFaces false) has none of their licenses.
export function bundledFaces(web, { documentFaces = true } = {}) {
  const manifest = JSON.parse(readFileSync(join(web, 'src/app/typography-fonts.json'), 'utf8'))
  const upstream = new Map(manifest.families.map((family) => [family.id, family.upstreamFace]))
  return manifest.licenses.filter((license) => documentFaces || !license.faces.every(documentFace)).map((license) => ({
    name: `${license.name} (${license.upstreamUrl}: the ${listed(license.faces.map((id) => upstream.get(id)))} faces, in web/public/fonts/leafen)`,
    text: text(join(web, license.localPath)),
  }))
}
