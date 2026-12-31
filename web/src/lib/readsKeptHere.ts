// The reads whose answers take the place of what this device keeps copies
// of: the list of workspaces and pages, a page with its blocks and databases,
// their rows, the path above a page, which pages kept offline changed, and
// which of the copies are closed now.
// From a server whose data is in another history than the copies are from — a
// backup was restored — such an answer would take away what the person is
// being asked about: a page they wrote after that backup stood empty behind
// the words "copy it first", and was not found once left (2026-12-30). So it
// isn't taken (apiTransport.ts), and the screens show their copies as they do
// away from the server, until the question is answered. What the server holds
// of the copies (/collaboration-state), files, searches, settings and
// everything of the server's own are read as ever.
const KEPT_HERE = /^\/(?:bootstrap|pages|data-sources|databases|database-containers|database-rows|offline-page-marks|closed-copies|workspaces\/[^/?]+\/page-paths)(?:[/?]|$)/u;

/** Whether a read of `path` (under the API root) is of what this device keeps a copy of. */
export function readsWhatIsKeptHere(path: string): boolean {
  return KEPT_HERE.test(path);
}
