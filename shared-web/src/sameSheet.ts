// Which sheet of a workbook is the one that was read, once another has saved
// it: for every screen that draws its sheets again (the office's
// readingPlace.ts, the drive's preview of a file seen only as pages).

/** Its place among the sheets there are now: the one of its name, or, given another name, the one in its place where there are as many; -1 for one gone. */
export function sameSheet(was: { name: string; names: readonly string[] }, now: readonly string[]): number {
  const named = now.indexOf(was.name);
  if (named >= 0 || was.names.length !== now.length) return named;
  const there = was.names.indexOf(was.name);
  // One that was there by its own name is itself, and no other renamed.
  return there >= 0 && !was.names.includes(now[there]) ? there : -1;
}
