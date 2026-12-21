import { api } from "@/api";

// Whether a server install has a one-time code for its away administrator
// (internal/app/administrator_sign_in_code.go), asked once a page load, by
// the sign-in screen's start beside what else it reads of the server
// (components/auth/authGateStart.ts) and by its ways themselves where the
// start didn't. The server answers a page opened from outside its network
// that it has none.

let asked: Promise<boolean> | null = null;
let answered: boolean | null = null;

/** Whether the server shows its administrator a code, asking where nobody has; one that doesn't answer shows none. */
export function askAdministratorCode(): Promise<boolean> {
  asked ??= api.askAdministratorSignInCode().then((answer) => answer.shown === true, () => false).then((shown) => (answered = shown));
  return asked;
}

/** The answer as it is now; null before it has come. */
export const administratorCodeAnswered = (): boolean | null => answered;
