import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { useProductToast } from "./productToast";

// "Log out of all accounts" signs the accounts out one after another, each on
// its own page. One the person kept, with those whose turn never came, or one
// on a server that couldn't be reached, is still signed in once it is over:
// it says so, by the accounts' names, on whatever screen it ends at.

const KEY = "leafen:v2:still-signed-in";
const TOLD_EVENT = "leafen:still-signed-in";

/** Still signed in here (`stays`), and logged out here though their server didn't hear of it (`open`). */
type Still = { stays: string[]; open: string[]; over: boolean };

function read(): Still {
  try {
    const kept = JSON.parse(window.sessionStorage.getItem(KEY) ?? "null") as Partial<Still> | null;
    const names = (value: unknown) => (Array.isArray(value) ? value.filter((one): one is string => typeof one === "string") : []);
    return { stays: names(kept?.stays), open: names(kept?.open), over: kept?.over === true };
  } catch {
    return { stays: [], open: [], over: false };
  }
}

function write(still: Still | null): void {
  try {
    if (still) window.sessionStorage.setItem(KEY, JSON.stringify(still));
    else window.sessionStorage.removeItem(KEY);
  } catch {
    // Kept nowhere, the accounts' menu alone shows who is signed in.
  }
}

/** A log out of all accounts begins: nothing is left of one before. */
export function forgetStillSignedIn(): void {
  write(null);
}

/** Notes accounts it leaves signed in, or whose server didn't hear. */
export function noteStillSignedIn({ stays = [], open = [] }: { stays?: string[]; open?: string[] }): void {
  if (!stays.length && !open.length) return;
  const still = read();
  write({ ...still, stays: [...new Set([...still.stays, ...stays])], open: [...new Set([...still.open, ...open])] });
}

/** It is over: this page says what is left, or, where it goes to another now (`leaving`), that one as it opens. */
export function tellStillSignedIn(leaving = false): void {
  write({ ...read(), over: true });
  if (!leaving) window.dispatchEvent(new Event(TOLD_EVENT));
}

/** Says what a log out of all accounts left, as the page opens and as one ends here; it stays until it is closed. */
export function useStillSignedIn(): void {
  const { t } = useTranslation("sidebar");
  const { notify } = useProductToast();
  useEffect(() => {
    const say = () => {
      const { stays, open, over } = read();
      if (!over) return;
      write(null);
      const until = (message: string, detail?: string) => notify(message, undefined, undefined, "none", detail, undefined, "until closed");
      if (open.length) until(t("remoteSignOutUnresolved"), open.join(", "));
      if (stays.length) until(t("logOutAllStillIn", { accounts: stays.join(", ") }));
    };
    say();
    window.addEventListener(TOLD_EVENT, say);
    return () => window.removeEventListener(TOLD_EVENT, say);
  }, [notify, t]);
}
