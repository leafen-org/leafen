// The language chosen before there is any account here: on the first screen
// (the app's first install and a
// server's first setup ask it first, chosen ahead from the device's
// language) or at the sign-in screen's foot (SignInLanguage.tsx). The screens
// before an account read in it — kept in this browser through a reload, the
// app's start and another tab, so the next sign-in page opened keeps it —
// and the first administrator's account takes it, so the
// language step after the name is not asked again; so does an account
// without a language yet that opens here next — made by an invitation's
// name, or made by an administrator and signed in to — whose language step
// is not asked either (2026-12-05: an invited person chose Khmer on the
// first screen and was asked it again after joining). Someone signing in to
// an account that has its language meets that language. Once an account
// here has its language, the choice is spent (forgetFirstRunLanguage).
// The phone app asks none: the language set on the device — for all its apps
// or for this one in the system's settings — is the person's choice there,
// read anew each time, so a device's language changed meanwhile counts.
//
// No i18n here: the page's start (i18n/index.ts) reads it.

import { browserLanguage } from "@/i18n/languages";
import { isPhoneApp } from "./packagedOrigins";

const STORAGE_KEY = "leafen:first-run-language";

let chosen: string | null = null;

/** The language preference chosen before an account in this browser, or "". */
export function firstRunLanguage(): string {
  if (isPhoneApp()) return browserLanguage();
  if (chosen !== null) return chosen;
  try {
    chosen = localStorage.getItem(STORAGE_KEY) ?? "";
  } catch {
    chosen = "";
  }
  return chosen;
}

/** Keeps the choice for this browser's screens before an account. */
export function keepFirstRunLanguage(preference: string): void {
  chosen = preference;
  try {
    localStorage.setItem(STORAGE_KEY, preference);
  } catch {
    // Kept for this page alone where the browser keeps nothing.
  }
}

/** Spends the choice once an account here has its language, and the one carried to an account being added. */
export function forgetFirstRunLanguage(): void {
  chosen = "";
  try {
    localStorage.removeItem(STORAGE_KEY);
  } catch {
    // Nothing kept where nothing can be.
  }
  forgetCarriedLanguage();
}

// Someone signed in who adds an account — on this server or another, whose
// sign-in, invitation or setup the app's window starts over at — meets that
// account's screens before it has a language in the one they read now, not
// the device's (2026-11-29: an app read in Vietnamese opened another
// server's invitation, and then its language step, in the Mac's Korean).
// It is this tab's, through the start over, and spent with the first
// screen's choice once that account has its language; signing out of every
// account here drops it, as the next person at the device is someone else.
// It stands for the person's choice (languageChosenAhead): the screens that
// would ask it keep the sign-in screen's foot to choose another
// (SignInLanguage.tsx).
const CARRIED_KEY = "leafen:added-account-language";

/** The language preference of the person adding an account in this tab, or "". */
export function carriedLanguage(): string {
  try {
    return sessionStorage.getItem(CARRIED_KEY) ?? "";
  } catch {
    return "";
  }
}

/** Keeps the language the person adding an account reads in, for that account's screens before it has one. */
export function carryLanguage(preference: string): void {
  try {
    sessionStorage.setItem(CARRIED_KEY, preference);
  } catch {
    // The account's screens read in the device's language where the tab keeps nothing.
  }
}

/**
 * The language that counts as chosen before an account here has one: the
 * first screen's (or the sign-in screen's foot, chosen over the rest), else
 * the one carried to an account being added — the person reads in it now,
 * so no language step asks it once more (2026-11-29: opening one's own space,
 * and another server's setup, offered the app's language on a step of its
 * own, to be gone on with by "계속"). A first setup takes either, and so does
 * an account without a language as it opens (AuthenticatedAccountGates). A
 * language this browser only took from the device is neither.
 */
export function languageChosenAhead(): string {
  return firstRunLanguage() || carriedLanguage();
}

/** Drops the language carried to an account being added. */
export function forgetCarriedLanguage(): void {
  try {
    sessionStorage.removeItem(CARRIED_KEY);
  } catch {
    // Nothing kept where nothing can be.
  }
}
