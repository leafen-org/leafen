import { useEffect, useRef, useState } from "react";
import { api } from "@/api";
import { signInThroughApp } from "@/lib/appSignIn";
import { isPackagedClient } from "@/lib/packagedClient";
import { serverOrigin } from "@/lib/serverOrigin";
import type { Session } from "@/types";
import {
  companyLoginRoad, goThroughCompanyLogin, goThroughCompanyLoginByApp, openCompanyLoginWindow, whenBackWithout, type CompanyLoginAnswer,
} from "../../../../shared-web/src/companyLogin";

/** Why a trip to the login ended on the screen before the server was asked: no window opened, or the person came back without finishing. */
type Ended = "blocked" | "left";

/**
 * Has the person go through the login they come in by again, to confirm it's
 * them for an action: in a window of the browser's, or from the app — its own
 * page, or a server's in a tab of its window — in the system's browser, which
 * comes back to it. What came is `onProof`'s to send;
 * `ended` is why nothing did, until something is tried anew.
 */
export function useLoginAgain({ session, action, says, onEdit, onProof }: {
  session: Session; action: string;
  /** The words for a trip that brought nothing: how it ended, or the server's refusal to begin it. */
  says(ended: Ended | { cause: unknown }): string;
  onEdit(): void;
  onProof(proof: CompanyLoginAnswer): Promise<unknown>;
}) {
  const [asking, setAsking] = useState(false);
  const [ended, setEnded] = useState("");
  const [tried, setTried] = useState(false);
  const trip = useRef<AbortController | null>(null);
  useEffect(() => () => trip.current?.abort(), []);

  function anew() {
    setEnded("");
    setTried(false);
    onEdit();
  }

  /** Lets the trip under way go, for another way to confirm. */
  function stop() {
    trip.current?.abort();
    setAsking(false);
    anew();
  }

  function begin() {
    // One begun before gives way to this one, opened while the press still counts.
    trip.current?.abort();
    const app = isPackagedClient(), tab = companyLoginRoad() === "app";
    const popup = app || tab ? null : openCompanyLoginWindow();
    anew();
    if (!app && !tab && !popup) {
      setAsking(false);
      setEnded(says("blocked"));
      return;
    }
    const asked = new AbortController();
    trip.current = asked;
    const current = () => trip.current === asked && !asked.signal.aborted;
    // Back without finishing: said so, with the button to start again; the window may finish yet.
    const left = () => { if (current()) { setAsking(false); setTried(true); setEnded(says("left")); } };
    const start = () => api.beginAccountReauthSSO(session, action, asked.signal);
    setAsking(true);
    void (popup ? goThroughCompanyLogin(popup, start, asked.signal, left)
      : tab ? goThroughCompanyLoginByApp(start, asked.signal, left) : throughApp(start, asked.signal, left)).then(async (answer) => {
      if (!current()) return;
      if (!answer) return left();
      setEnded("");
      setTried(true);
      await onProof(answer);
      if (current()) setAsking(false);
    }, (cause: unknown) => {
      if (!current()) return;
      setAsking(false);
      setEnded(says({ cause }));
    });
  }

  return { asking, ended, tried, anew, stop, begin };
}

/** The app's own page: the login goes on in the system's browser and comes back to the app (lib/appSignIn.ts); null where it was left. */
async function throughApp(begin: () => Promise<{ ticket: string; start: string }>, signal: AbortSignal, left: () => void): Promise<CompanyLoginAnswer | null> {
  const begun = await begin();
  // The browser doesn't say that its tab was closed: the person is back at the app without it.
  const letGo = whenBackWithout(left);
  const back = await signInThroughApp(`${serverOrigin()}${begun.start}`, "reauthCompletion", signal).finally(letGo);
  return back ? { ssoTicket: begun.ticket, ssoCode: back.code, ssoVerifier: back.verifier } : null;
}
