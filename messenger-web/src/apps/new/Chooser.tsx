// The first of the "Create new app" windows: what to begin from — a template or
// from scratch, on the left —, and beside it what to paste into a coding agent
// that makes one, and how that goes.
import { useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import * as I from "../../icons";
import type { Word, Words } from "../../words";
import type { Begin } from "./templates";

const TEMPLATES: [Begin, Word, Word, string][] = [
  ["agent", "appBeginAgent", "appBeginAgentAbout", "m-app-begin-agent"],
  ["starter", "appBeginStarter", "appBeginStarterAbout", "m-app-begin-starter"],
];
const SCRATCH: [Begin, Word, Word][] = [
  ["manifest", "appBeginManifest", "appBeginManifestAbout"],
  ["scratch", "appBeginScratch", "appBeginScratchAbout"],
];

/** Where a coding agent reads how to make an app for this server's
 * messenger: Leafen's own instructions, the server it is to make it on
 * named after them, as each Leafen is its own. */
export const AGENT_SETUP = "https://raw.githubusercontent.com/leafen-org/leafen/main/docs/agent-setup.md";

function Choice({ begin, title, about, mark, picked, onPick }: { begin: Begin; title: string; about: string; mark: React.ReactNode; picked: boolean; onPick: (begin: Begin) => void }) {
  return (
    <div className="m-app-begin" role="radio" aria-checked={picked} tabIndex={0} onClick={() => onPick(begin)}
      onKeyDown={(event) => (event.key === " " || event.key === "Enter") && (event.preventDefault(), onPick(begin))}>
      {mark}
      <span><strong>{title}</strong><small>{about}</small></span>
    </div>
  );
}

export function Chooser({ t, onClose, onContinue }: { t: Words; onClose: () => void; onContinue: (begin: Begin) => void }) {
  const [picked, setPicked] = useState<Begin | null>(null);
  const [copied, setCopied] = useState(false);
  const prompt = t("appCodingAgentPrompt", { url: AGENT_SETUP, origin: window.location.origin });
  const scratchMark = (begin: Begin) => <span className="m-app-begin-mark">{begin === "manifest" ? <I.File size={20} /> : <I.Sliders size={20} />}</span>;
  return (
    <form className="m-modal m-app-new" role="dialog" aria-label={t("appNewTitle")} onClick={(event) => event.stopPropagation()}
      onSubmit={(event) => (event.preventDefault(), picked && onContinue(picked))}>
      <div className="m-dialog-head">
        <h2>{t("appNewTitle")}</h2>
        <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={20} /></button>
      </div>
      <div className="m-app-begins">
        <div className="m-app-begin-list" role="radiogroup" aria-label={t("appNewTitle")}>
          <p className="m-app-begin-head">{t("appFromTemplate")}</p>
          {TEMPLATES.map(([begin, title, about, mark]) => (
            <Choice key={begin} begin={begin} title={t(title)} about={t(about)} picked={picked === begin} onPick={setPicked}
              mark={<span className={`m-app-begin-mark ${mark}`}>{begin === "agent" ? <I.Robot size={20} /> : <I.Bubbles size={20} />}</span>} />
          ))}
          <p className="m-app-begin-head">{t("appFromName")}</p>
          {SCRATCH.map(([begin, title, about]) => (
            <Choice key={begin} begin={begin} title={t(title)} about={t(about)} picked={picked === begin} onPick={setPicked} mark={scratchMark(begin)} />
          ))}
        </div>
        <div className="m-app-coding" role="group" aria-label={t("appCodingAgent")}>
          <p className="m-app-begin-head">{t("appCodingAgent")}</p>
          <p className="m-app-coding-say">{t("appCodingAgentPaste")}</p>
          <div className="m-app-coding-prompt">
            <code>{prompt}</code>
            <button type="button" className="m-icon-button" aria-label={t("copy")} onClick={() => void copyText(prompt).then(setCopied)}>
              {copied ? <I.Check size={16} /> : <I.Copy size={16} />}
            </button>
          </div>
          <p className="m-app-coding-say">{t("appHowItWorks")}</p>
          <ul className="m-app-coding-how">
            <li><I.ArrowDown size={16} /> {t("appCodingAgentStep1")}</li>
            <li><I.Bubbles size={16} /> {t("appCodingAgentStep2")}</li>
            <li><I.Play size={16} /> {t("appCodingAgentStep3")}</li>
          </ul>
        </div>
      </div>
      <div className="m-modal-buttons">
        <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
        <button type="submit" className="m-green" disabled={!picked}>{t("appContinue")}</button>
      </div>
    </form>
  );
}
