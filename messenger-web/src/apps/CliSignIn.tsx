// The window "/slackauthticket <ticket>" opens, drawn as an app's window
// (kit/Windows.tsx): what the Slack CLI may do once let in, each a line of
// its own; Confirm lets it work as the person in this workspace, or, where
// they are in more of the organization's (org, its name), in all of those, and the
// window turns to the challenge code to give the CLI, which trades it and
// the ticket for its token. Its words are in English whatever the screen's
// language, as the CLI's own are.
import { useEffect, useRef, useState } from "react";

import { callMethod } from "../api";
import { Over } from "../Confirm";
import { EmojiFace } from "../EmojiFace";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import type { Word, Words } from "../words";

// What the CLI's token can do, as the server lets a configuration token.
const CAN: Word[] = ["cliCanSeeApps", "cliCanDeploy", "cliCanSeeConfig", "cliCanConfigure", "cliCanReadData", "cliCanWriteData", "cliCanMakeTriggers",
  "cliCanSeeTriggers", "cliCanSeePeople"];

export function CliSignIn({ t, ticket, org, onClose }: { t: Words; ticket: string; org: string; onClose: () => void }) {
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  const [code, setCode] = useState("");
  const own = useRef<HTMLDivElement>(null);
  // It takes the keys as it opens, as an app's window does.
  useEffect(() => own.current?.focus(), []);
  const confirm = async () => {
    setGoing(true);
    setWhy("");
    const answer = await callMethod("apps.hosted.authTicket.allow", { ticket });
    setGoing(false);
    if (answer.ok) setCode(String(answer.challenge));
    else setWhy(answer.error);
  };
  return (
    <Over onClose={() => undefined}>
      <div ref={own} tabIndex={-1} className="m-modal m-kit-window m-cli-sign-in" role="dialog" aria-modal="true" aria-label={t(code ? "cliCodeTitle" : "cliSignInTitle")}
        onClick={(event) => event.stopPropagation()} onKeyDown={(event) => event.key === "Escape" && onClose()}>
        <div className="m-dialog-head">
          <h2>{t(code ? "cliCodeTitle" : "cliSignInTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-kit-body">
          {code ? (
            <>
              <p>{t("cliCodeSay")}</p>
              <p><strong>{code}</strong></p>
            </>
          ) : (
            <>
              <p><strong>{t("cliSignInAsks")}</strong>:</p>
              <ul className="m-cli-can">
                {CAN.map((word) => <li key={word}><EmojiFace name="black_small_square" /> {t(word)}</li>)}
              </ul>
              {org && <p>{t("cliSignInOrg", { org })}</p>}
            </>
          )}
        </div>
        {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
        <div className="m-modal-buttons">
          {code ? (
            <button type="button" className="m-plain" onClick={onClose}>{t("cliCodeClose")}</button>
          ) : (
            <>
              <button type="button" className="m-plain" onClick={onClose}>{t("cliSignInCancel")}</button>
              <button type="button" className="m-green" disabled={going} aria-busy={going || undefined} onClick={() => void confirm()}>{t("cliSignInConfirm")}</button>
            </>
          )}
        </div>
      </div>
    </Over>
  );
}
