// A Grid organization's "Create workspace" window, as Slack's Workspaces
// page opens it: the workspace's name, its domain and what it says of itself
// (all three asked before going on), then how the organization's people come
// in — by request unless another is chosen. Made, it has a general and a
// social channel, named as the first workspace's were, and it opens: every
// workspace shown again, at its general channel.
import { useState } from "react";

import { addressPath } from "../address";
import { callMethod } from "./adminCalls";
import { Over } from "../Confirm";
import { readEvery } from "../every";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import type { RawChannel } from "../raw";
import { generalFrom } from "../Start";
import { showAllPlaces } from "../usePlaceView";
import type { Word, Words } from "../words";

/** How the organization's people come in, by Slack's API words, as the page names each. */
export const ACCESSES: [string, Word, Word][] = [
  ["open", "accessOpen", "wsAccessOpenHelp"],
  ["invite_only", "accessByRequest", "wsAccessRequestHelp"],
  ["closed", "accessInviteOnly", "wsAccessInviteHelp"],
  ["unlisted", "accessHidden", "wsAccessHiddenHelp"],
];

// The server's bounds: a name of 80, a domain of 21, a description of 250.
const NAME = 80;
const DOMAIN = 21;
const ABOUT = 250;

/** Opens a workspace one is in — just made, joined or launched — at its
 * general channel, every workspace shown again, so it isn't left behind the
 * one the sidebar was kept to. */
export async function openWorkspace(team: string) {
  const read = await readEvery<RawChannel>("conversations.list", "channels", { team_id: team, types: "public_channel" });
  const general = (read.ok ? read.items : []).find((one) => one.is_general);
  showAllPlaces();
  window.location.assign(general ? addressPath(team, general.id) : "/messenger/");
}

export function WorkspaceCreate({ t, onClose }: { t: Words; onClose: () => void }) {
  const [step, setStep] = useState<"name" | "access">("name");
  const [name, setName] = useState("");
  const [domain, setDomain] = useState("");
  const [about, setAbout] = useState("");
  const [access, setAccess] = useState("invite_only");
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState("");
  const filled = name.trim() !== "" && domain !== "" && about.trim() !== "";
  const make = async () => {
    setBusy(true);
    setRefusal("");
    const made = await callMethod("admin.teams.create", {
      team_name: name.trim(), team_domain: domain, team_description: about.trim(), team_discoverability: access,
      general_name: t("generalSuffix", { domain: generalFrom(name.trim()) || domain }), social_name: t("social"),
    });
    if (!made.ok) {
      setBusy(false);
      // A domain or a name the server won't take is mended where it was written.
      if (made.error === "domain_taken" || made.error === "invalid_domain" || made.error === "invalid_name") setStep("name");
      return setRefusal(whyWords(t, made.error));
    }
    await openWorkspace(String(made.team));
  };
  const counted = (left: number) => <span className="m-name-left">{left}</span>;
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-workspace-create" role="dialog" aria-label={t(step === "name" ? "wsCreateTitle" : "wsAccessTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t(step === "name" ? "wsCreateTitle" : "wsAccessTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={20} /></button>
        </div>
        {step === "name" ? (
          <form onSubmit={(event) => (event.preventDefault(), filled && setStep("access"))}>
            <p className="m-dialog-sub">{t("wsCreateIntro")}</p>
            <label className="m-field-label" htmlFor="m-ws-name">{t("wsCreateName")}</label>
            <div className="m-name-field">
              <input id="m-ws-name" autoFocus maxLength={NAME} value={name} onChange={(event) => setName(event.target.value)} />
              {name && counted(NAME - name.length)}
            </div>
            <label className="m-field-label" htmlFor="m-ws-domain">{t("wsCreateDomain")}</label>
            <div className="m-name-field">
              <input id="m-ws-domain" maxLength={DOMAIN} value={domain} onChange={(event) => setDomain(event.target.value.toLowerCase().replace(/[^a-z0-9-]/g, ""))} />
              {domain && counted(DOMAIN - domain.length)}
            </div>
            <p className="m-field-help">{t("wsCreateDomainHelp")}</p>
            <label className="m-field-label" htmlFor="m-ws-about">{t("wsCreateAbout")}</label>
            <div className="m-name-field m-ws-about">
              <textarea id="m-ws-about" maxLength={ABOUT} value={about} onChange={(event) => setAbout(event.target.value)} />
              {about && counted(ABOUT - about.length)}
            </div>
            <p className="m-field-help">{t("wsCreateAboutHelp")}</p>
            {refusal && <p className="m-start-error">{refusal}</p>}
            <div className="m-modal-buttons">
              <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
              <button type="submit" className="m-green" disabled={!filled}>{t("next")}</button>
            </div>
          </form>
        ) : (
          <>
            <p className="m-dialog-sub">{t("wsAccessIntro")}</p>
            <div role="radiogroup" aria-label={t("wsAccessTitle")}>
              {ACCESSES.map(([value, word, help]) => (
                <label key={value} className="m-choice m-ws-access">
                  <input type="radio" name="m-ws-access" checked={access === value} onChange={() => setAccess(value)} />
                  <span>{t(word)}<small>{t(help)}</small></span>
                </label>
              ))}
            </div>
            {refusal && <p className="m-start-error">{refusal}</p>}
            <div className="m-modal-buttons">
              <button type="button" className="m-plain" disabled={busy} onClick={() => setStep("name")}>{t("accessPrevious")}</button>
              <button type="button" className="m-green" aria-busy={busy} disabled={busy} onClick={() => void make()}>{t("createWorkspaceButton")}</button>
            </div>
          </>
        )}
      </div>
    </Over>
  );
}
