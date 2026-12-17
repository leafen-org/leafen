// The macOS app's Info.plist, which scripts/package-desktop.mjs writes into
// the app bundle: the app's name, identifier and version, the oldest macOS it
// opens on, its icon, the languages its window speaks (so the items macOS adds
// to the menu bar itself — AutoFill, dictation, emoji, Close All — speak the
// system's one too), the leafen: links it opens, the plain http it may reach
// and why it asks for the device's location, camera and microphone.

import { systemAskWords } from './system-ask-words.mjs'

// The text macOS shows when it asks for the device's location for the app,
// in English; the bundle's <language>.lproj/InfoPlist.strings say it in the
// others (scripts/system-ask-words.mjs).
export const macLocationUse = systemAskWords('en').location
const { computerCamera: macCameraUse, microphone: macMicrophoneUse } = systemAskWords('en')

export function macInfoPlist({ executable, appId, version, minimum, languages }) {
  const entries = [
    ['CFBundleExecutable', executable], ['CFBundleIdentifier', appId], ['CFBundleName', 'Leafen'], ['CFBundleDisplayName', 'Leafen'],
    ['CFBundlePackageType', 'APPL'], ['CFBundleShortVersionString', version.replace(/-.*$/u, '')], ['CFBundleVersion', version.replace(/-.*$/u, '')], ['CFBundleIconFile', 'Leafen'], ['CFBundleIconName', 'Leafen'],
    ['LSMinimumSystemVersion', minimum], ['LSApplicationCategoryType', 'public.app-category.productivity'],
    ['CFBundleDevelopmentRegion', 'en'],
  ]
  // Plain http the window may reach: what macOS lets an app reach in plain by
  // itself — an IP address, a one-word name, a .local name — and a name under
  // localhost, which is this computer as it is to a browser (2026-12-02: a
  // server at http://<name>.localhost was "no Leafen server answered" in the
  // app while 127.0.0.1 and the browser reached it; the system's App Transport
  // Security refused the name). Any other name stays https, which the window
  // says before it asks (web/src/lib/plainAddress.ts).
  const macTransportSecurity = `  <key>NSAppTransportSecurity</key>
  <dict>
    <key>NSAllowsLocalNetworking</key><true/>
    <key>NSExceptionDomains</key>
    <dict><key>localhost</key><dict><key>NSIncludesSubdomains</key><true/><key>NSExceptionAllowsInsecureHTTPLoads</key><true/></dict></dict>
  </dict>`
  // Why the app asks for the device's location, which macOS shows in its ask
  // the first time a place's "Current location" is pressed: without it macOS
  // refuses every ask and never lists the app under Location Services
  // (desktop/geolocation_darwin.m, and the entitlement beside the others).
  const locationUse = `  <key>NSLocationWhenInUseUsageDescription</key><string>${macLocationUse}</string>
  <key>NSLocationUsageDescription</key><string>${macLocationUse}</string>`
  // Why it asks for the camera and the microphone, which the messenger's
  // clips and huddles and an app's frame allowed them ask for in the app's
  // window: without them macOS ends the app the moment a page there asks.
  const captureUse = `  <key>NSCameraUsageDescription</key><string>${macCameraUse}</string>
  <key>NSMicrophoneUsageDescription</key><string>${macMicrophoneUse}</string>`
  return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
${entries.map(([key, value]) => `  <key>${key}</key><string>${value}</string>`).join('\n')}
  <key>NSHighResolutionCapable</key><true/>
  <key>CFBundleLocalizations</key>
  <array>${languages.map((language) => `<string>${language}</string>`).join('')}</array>
  <key>CFBundleURLTypes</key>
  <array><dict><key>CFBundleURLName</key><string>${appId}.links</string><key>CFBundleURLSchemes</key><array><string>leafen</string></array></dict></array>
${macTransportSecurity}
${locationUse}
${captureUse}
</dict>
</plist>
`
}
