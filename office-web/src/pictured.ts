// An editor takes the place of the pages read till then only once it has
// drawn the file: it is let be seen under them first, and they go after.
// Taken away as it was let be seen, they left an empty editor for a moment.
export const nextPicture = () => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done())));
/** How long that is waited for: a tab no one looks at draws nothing. */
const PICTURED_MS = 500;

/** Once what was just let be seen is drawn; `ready`, where the editor can be asked, tells that it has the file to draw. */
export const pictured = (ready: () => Promise<unknown> = nextPicture): Promise<unknown> => Promise.race([
  nextPicture().then(ready).then(nextPicture).catch(() => undefined),
  new Promise((done) => window.setTimeout(done, PICTURED_MS)),
]);
