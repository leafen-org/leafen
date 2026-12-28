// When the language a person reads in is known, for what a screen starts
// before it has read it. A browser keeps each account's language from the last
// time it was read (languages.ts); where it keeps none yet — a new device, or
// the first page after signing in at a service's own address — the screen
// starts in the browser's own and turns to the account's once it is read
// (accountLanguage.ts). What is drawn once, or kept for good, by the language
// of that first moment stayed wrong over a screen that had turned: so it asks
// here.
import { loadSession } from "./authSessionStore";
import { accountLanguageKnown, onLanguageKept } from "./languages";
import { inPhoneApp } from "./packagedOrigins";
import { languageRead } from "./sharedWords";

// What a page waits for the account's language before it goes by the
// browser's, where it can't be read or none of its screens reads it.
const WAIT_MS = 1500;

/**
 * Hears the language the person reads in: at once where it is known, else as
 * soon as it is read, or not said in a moment; and again as it changes.
 * Answers the way to stop hearing.
 */
export function followLanguageRead(heard: (language: string) => void): () => void {
  let said = "", waits = 0;
  const say = () => {
    window.clearTimeout(waits);
    const language = languageRead();
    if (language !== said) heard((said = language));
  };
  const userId = loadSession()?.user.id ?? "";
  // The phone app's is the device's, whatever the account chose.
  if (!userId || inPhoneApp() || accountLanguageKnown(userId)) say();
  else waits = window.setTimeout(say, WAIT_MS);
  const stop = onLanguageKept(say);
  return () => {
    window.clearTimeout(waits);
    stop();
  };
}

/** The language the person reads in, once it is known. */
export function languageKnown(): Promise<string> {
  return new Promise((known) => {
    let stop = () => undefined as void, over = false;
    stop = followLanguageRead((language) => {
      over = true;
      stop();
      known(language);
    });
    if (over) stop();
  });
}

/**
 * Stands a card the shared layer draws itself over a screen: put on the page
 * once the person's language is known, and drawn anew in its place as that
 * changes, until it is taken off the page. `stood` hears each one put there.
 * Answers the way to take it away.
 */
export function standCard(draw: (language: string) => HTMLElement, stood?: (card: HTMLElement) => void): () => void {
  let card: HTMLElement | null = null, stop = () => undefined as void;
  stop = followLanguageRead((language) => {
    // Closed by the person meanwhile: it isn't put back for a language.
    if (card && !card.isConnected) return stop();
    const next = draw(language);
    if (card) card.replaceWith(next);
    else document.body.append(next);
    card = next;
    stood?.(next);
  });
  return () => {
    stop();
    card?.remove();
  };
}
