import { appleTouchDevice } from "./iosViewport";

// Leafen's own file kinds, which no system knows the type of: an app's package
// and a commercial license.
const OWN_EXTENSIONS = new Set([".leafenapp", ".leafen-license"]);

/**
 * What a file picker given `accept` lets a person choose. An iPhone's or an
 * iPad's picker matches files by the system's types, and finds none for an
 * extension of Leafen's own: such files showed greyed, a "?" for their icon,
 * and couldn't be chosen, so a phone couldn't install an app from its file
 * (in iPhone 17 Safari, "Install from file" over a
 * .leafenapp in Files). There the picker takes any file as well, a kind of
 * file added to the list rather than the list dropped, so it still opens
 * straight on the files, and what is chosen is checked as before, the server
 * refusing a file that isn't one. A computer's picker lists the kinds
 * given, by their extensions, as it did.
 */
export function fileAccept(accept: string): string {
  const own = accept.split(",").some((kind) => OWN_EXTENSIONS.has(kind.trim().toLowerCase()));
  return own && appleTouchDevice() ? `${accept},application/octet-stream` : accept;
}
