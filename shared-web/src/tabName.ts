// What the page's tab is called, in the words the screens speak. A name holds
// a word of theirs — the service's, "Trash" — beside what the person named,
// and the screens go on in another language as the person chooses one
// (accountLanguage.ts), with what is open left as it is: so a page says how
// its tab is named, not the name alone, and it is said again in the new words.
let naming: (() => string) | null = null;

/** Names the page's tab what `name` gives now, and again each time the screens come to speak another language. */
export function nameTab(name: () => string): void {
  naming = name;
  document.title = name();
}

/** Names the tab once more: the screens speak another language from now on. */
export function nameTabAgain(): void {
  if (naming) document.title = naming();
}
