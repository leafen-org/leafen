// What the messenger shows in place of itself while the reader is kept out:
// their workspace asks everyone for a second factor and their sign-ins have
// none — set it up on the account, then come back, as Slack keeps out who
// hasn't set up two-factor authentication where it is required —, or an
// administrator paused their access (a frontline member's) or deactivated
// them, which is looked at again now and then, so it opens by itself once
// they may come in.
import { useEffect, useState } from "react";

import { callMethod, onKeptOut, type KeptOut } from "./api";
import { words, type Word } from "./words";

const LOOK_AGAIN = 60_000;

const SAID: Record<KeptOut, [Word, Word]> = {
  two_factor_setup_required: ["secWallTitle", "secWallHelp"],
  access_paused: ["pausedWallTitle", "pausedWallHelp"],
  account_inactive: ["goneWallTitle", "goneWallHelp"],
};

/** Why the reader is kept out, as a call of theirs was refused; null while
 * they aren't. */
export function useKeptOut(): KeptOut | null {
  const [why, setWhy] = useState<KeptOut | null>(null);
  useEffect(() => onKeptOut(setWhy), []);
  return why;
}

export function KeptOutWall({ why }: { why: KeptOut }) {
  const t = words();
  const factor = why === "two_factor_setup_required";
  useEffect(() => {
    if (factor) return;
    const look = () => void callMethod("auth.test").then((answer) => answer.ok && window.location.reload());
    const again = setInterval(look, LOOK_AGAIN);
    const back = () => document.visibilityState === "visible" && look();
    document.addEventListener("visibilitychange", back);
    return () => {
      clearInterval(again);
      document.removeEventListener("visibilitychange", back);
    };
  }, [factor]);
  const [title, help] = SAID[why];
  return (
    <main className="m-factor-wall">
      <div>
        <h1>{t(title)}</h1>
        <p>{t(help)}</p>
        <span>
          {factor && <a className="m-green" href="/account">{t("secWallSetUp")}</a>}
          <button type="button" className="m-outline" onClick={() => window.location.reload()}>{t("secWallAgain")}</button>
        </span>
      </div>
    </main>
  );
}
