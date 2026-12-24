// The window from the setup card's "워크스페이스 로고 추가": the workspace's
// icon now, a file picked for it, what makes a good one, and Save — the picture
// the server takes is the workspace's at once (admin.teams.settings.setIcon, as
// the workspace's own details set it).
import { useEffect, useMemo, useRef, useState } from "react";

import { teamHere } from "./address";
import { callMethod } from "./api";
import { Over } from "./Confirm";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import { PHOTO_MOST_MB, tooHeavy } from "./photoMost";
import { WorkspaceIcon } from "./ui";
import type { Words } from "./words";

export function SetupLogo({ t, workspace, onClose }: { t: Words; workspace: string; onClose: () => void }) {
  const [file, setFile] = useState<File | null>(null);
  const [saving, setSaving] = useState(false);
  const [why, setWhy] = useState("");
  const picker = useRef<HTMLInputElement>(null);
  // The file picked, shown where the icon is until it is saved.
  const shown = useMemo(() => (file ? URL.createObjectURL(file) : ""), [file]);
  useEffect(() => () => void (shown && URL.revokeObjectURL(shown)), [shown]);
  const save = async () => {
    if (!file) return;
    if (tooHeavy(file)) return setWhy(t("why_too_large"));
    setSaving(true);
    const form = new FormData();
    form.append("team_id", teamHere());
    form.append("image", file);
    const answer = await callMethod("admin.teams.settings.setIcon", form);
    setSaving(false);
    if (answer.ok) onClose();
    else setWhy(whyWords(t, answer.error));
  };
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-setup-logo" role="dialog" aria-label={t("setupLogoTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("setupLogoTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <p>{t("setupLogoHelp")}</p>
        <strong className="m-setup-logo-label">{t("setupLogoIcon")}</strong>
        <div className="m-setup-logo-body">
          <span className="m-workspace-icon">{shown ? <img src={shown} alt="" /> : <WorkspaceIcon workspace={workspace} />}</span>
          <div>
            <span className="m-setup-logo-pick">
              <button type="button" className="m-outline" onClick={() => picker.current?.click()}>{t("setupLogoPick")}</button>
              <span>{file?.name ?? t("setupLogoNone")}</span>
            </span>
            <ul>
              <li>{t("setupLogoTip1")}</li>
              <li>{t("setupLogoTip2")}</li>
              <li>{t("setupLogoTip3")}</li>
              <li>{t("setupLogoTip4")}</li>
              <li>{t("setupLogoTip5", { size: PHOTO_MOST_MB })}</li>
            </ul>
          </div>
        </div>
        <input ref={picker} type="file" accept="image/png,image/jpeg,image/gif,image/webp" hidden
          onChange={(event) => (setWhy(""), setFile(event.target.files?.[0] ?? null), (event.target.value = ""))} />
        {why && <p className="m-kit-wrong" role="alert">{why}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={!file || saving} aria-busy={saving} onClick={() => void save()}>{t("save")}</button>
        </div>
      </div>
    </Over>
  );
}
