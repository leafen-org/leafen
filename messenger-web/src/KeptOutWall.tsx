// What the messenger shows in place of itself while the reader is kept out:
// their workspace asks everyone for a second factor and their sign-ins have
// none, as Slack keeps out who hasn't set up two-factor authentication where
// it is required — the step still missing asked for (secondFactorStep.ts:
// set it up on the account, confirm this sign-in with a code, or sign out
// the account's other sign-ins without one) —, or an administrator paused
// their access (a frontline member's) or deactivated them, which is looked
// at again now and then, so it opens by itself once they may come in.
import { confirmSecondFactor, readSecondFactorStep, signOutWithoutSecondFactor, type SecondFactorStep } from "@leafen/shared-web/secondFactorStep";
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
    // quiet: looked at again in a minute, and as the page comes back.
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
        {factor ? <FactorStep /> : (
          <>
            <p>{t(help)}</p>
            <span><button type="button" className="m-outline" onClick={() => window.location.reload()}>{t("secWallAgain")}</button></span>
          </>
        )}
      </div>
    </main>
  );
}

/** The step a second factor still asks of the reader; setting it up on the
 * account where it couldn't be read. */
function FactorStep() {
  const t = words();
  const [step, setStep] = useState<SecondFactorStep | null | undefined>(undefined);
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState("");
  useEffect(() => void readSecondFactorStep().then(setStep), []);
  const run = async (action: () => Promise<boolean>, refused: Word) => {
    setBusy(true);
    setFailed("");
    if (await action()) return window.location.reload();
    setBusy(false);
    setFailed(t(refused));
  };
  const again = <button type="button" className="m-outline" onClick={() => window.location.reload()}>{t("secWallAgain")}</button>;
  if (step === undefined) return <p role="status" aria-busy="true">{t("kitLoading")}</p>;
  if (step?.kind === "confirm") {
    return (
      <>
        <p>{t("secWallConfirmHelp")}</p>
        <form className="m-factor-code" onSubmit={(event) => (event.preventDefault(), void run(() => confirmSecondFactor(code), "secWallConfirmFailed"))}>
          <input value={code} aria-label={t("secWallCode")} placeholder="123456" inputMode="numeric" autoComplete="one-time-code" maxLength={6} disabled={busy}
            onChange={(event) => setCode(event.target.value.replace(/\D/gu, "").slice(0, 6))} />
          <button type="submit" className="m-green" disabled={busy || code.length !== 6}>{t("secWallConfirm")}</button>
        </form>
        {failed && <p role="alert">{failed}</p>}
      </>
    );
  }
  if (step?.kind === "others") {
    return (
      <>
        <p>{t("secWallOthersHelp", { count: step.count })}</p>
        <span>
          <button type="button" className="m-green" disabled={busy} onClick={() => void run(signOutWithoutSecondFactor, "secWallSignOutFailed")}>{t("secWallSignOut")}</button>
          {again}
        </span>
        {failed && <p role="alert">{failed}</p>}
      </>
    );
  }
  return (
    <>
      <p>{t("secWallHelp")}</p>
      <span>
        {step?.kind !== "retry" && <a className="m-green" href="/account">{t("secWallSetUp")}</a>}
        {again}
      </span>
    </>
  );
}
