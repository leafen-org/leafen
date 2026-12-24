package appframe

import _ "embed"

// Language is Leafen's own script that runs in an app's page before the app's
// own: some browsers hold nothing of a few languages Leafen speaks (Chrome of
// Khmer, Nepali or Sinhala, among others) and write a day in them in their
// own language, or by the month's number. The page around the app's has the
// table of how such a language is written (shared-web/src/languageWriting.ts),
// hands it over with the first word of who reads, { writing: { language,
// table } } beside the app's context, and the browser's Intl answers from it
// here too, in every app, before the app hears its context. What is handed
// over is taken out of the message: it is no part of what an app is told.
//
//go:embed language.generated.js
var Language []byte
