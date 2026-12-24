// Before an approval is asked of someone who can't open the file: shared with
// them, opened to the organization, or left to them to ask. Opening it to
// anyone with the link is the share window's alone: an approval is asked of
// people named, and no one else has to see the file for it.
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { useState, type ReactNode } from "react";
import { api, type DriveFile } from "../api";
import { useDialogKeyboard } from "../dialogs/dialogKeyboard";
import { t } from "../i18n";
import { Icon } from "../icons";
import { openTo, useWider } from "../share/accessChecker";
import { Face, PickButton, useEscape, type Pick } from "../share/parts";
import { keyOf, type Chip } from "../share/PeopleField";
import { roleName, roles } from "../share/roles";
import { guideUrl, openOutside } from "../shell/guide";
import { useDrive } from "../state";

type Way = "people" | "audience" | "none";

export function ApprovalAccess({ file, people, busy, onBack, onSend }: { file: DriveFile; people: Chip[]; busy: boolean; onBack: () => void; onSend: (without: boolean) => Promise<void> }) {
  const { fail } = useDrive();
  const wider = useWider(file);
  const mayShare = file.capabilities?.canShare !== false;
  const [way, setWay] = useState<Way>(mayShare ? "people" : "none");
  const [given, setGiven] = useState<Partial<Record<Way, (typeof roles)[number]>>>({});
  const [sharing, setSharing] = useState(false);
  useEscape(onBack);
  const keyboard = useDialogKeyboard();
  const roleOf = (each: Way) => given[each] ?? "commenter";
  const go = async () => {
    setSharing(true);
    try {
      if (way === "people") for (const chip of people) await api.share(file.id, { type: "user", emailAddress: keyOf(chip), role: roleOf(way) }, { sendNotificationEmail: false });
      if (way === "audience" && wider.audience) await openTo(file, wider.audience, roleOf(way));
      await onSend(way === "none");
    } catch (error) {
      fail(error);
    }
    setSharing(false);
  };
  const choice = (each: Way, label: string, whom?: ReactNode) => (
    <div className="access-way">
      <label className="share-check">
        <input type="radio" name="way" checked={way === each} disabled={each !== "none" && !mayShare} onChange={() => setWay(each)} />
        <span>{label}</span>
      </label>
      {whom && <div className="access-whom">{whom}</div>}
      {each !== "none" && (
        <div className="access-whom">
          <PickButton
            className="boxed" label={roleName(roleOf(each))} name={t("share.role")} disabled={!mayShare}
            picks={roles.map((role): Pick => ({ label: roleName(role), choice: true, checked: roleOf(each) === role, onPick: () => (setWay(each), setGiven({ ...given, [each]: role })) }))}
          />
        </div>
      )}
    </div>
  );
  return (
    <div className="scrim" onMouseDown={(event) => event.target === event.currentTarget && onBack()}>
      <div className="share-confirm access-ask" {...keyboard} role="dialog" aria-label={t("approval.needAccess", { name: fileNameInLine(file.name) })}>
        <div className="access-head">
          <h2>{t("approval.needAccess", { name: fileNameInLine(file.name) })}</h2>
          <button className="icon-button small" aria-label={t("help.help")} data-tip={t("help.help")} onClick={() => openOutside(guideUrl("sharing"))}><Icon name="help" size={20} /></button>
        </div>
        {choice("people", t("approval.shareWithThem"), people.map((chip) => (
          <span key={chip.key} className="share-chip">
            <Face name={chip.name} small /> <span className="share-chip-name">{chip.name}</span>
          </span>
        )))}
        {wider.audience && choice("audience", t("approval.openToOrganization", { organization: wider.name }))}
        {choice("none", t("approval.leaveAccess"))}
        <div className="share-confirm-foot">
          <button className="text-button" onClick={onBack}>{t("share.cancel")}</button>
          <button className="text-button" disabled={busy || sharing} onClick={() => void go()}>{t("share.send")}</button>
        </div>
      </div>
    </div>
  );
}
