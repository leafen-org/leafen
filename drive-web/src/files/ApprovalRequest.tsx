// Asking people to approve a file: whom, with what words and by when, and
// whether it is locked meanwhile. Where one of them can't open the file, who
// asks says how they will (ApprovalAccess.tsx).
import { useState } from "react";
import { api, ApiError, type DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Check, MessageField } from "../share/parts";
import { keyOf, PeopleField, type Chip } from "../share/PeopleField";
import { useDrive } from "../state";
import { ApprovalAccess } from "./ApprovalAccess";
import { DueButton, Feedback } from "./approvalParts";
import "../share/share.css";
import "./approvals.css";

export function ApprovalRequest({ file, onSent }: { file: DriveFile; onSent: () => void }) {
  const { closeDialog, fail } = useDrive();
  const [chips, setChips] = useState<Chip[]>([]);
  const [message, setMessage] = useState("");
  const [due, setDue] = useState("");
  const [lockFirst, setLockFirst] = useState(false);
  const [same, setSame] = useState(true);
  const [busy, setBusy] = useState(false);
  const [shut, setShut] = useState<Chip[] | null>(null);
  const send = async (without = false) => {
    if (!chips.length || busy) return;
    setBusy(true);
    try {
      await api.startApproval(file.id, {
        reviewerEmails: chips.map(keyOf), message, dueTime: due || undefined,
        lockFile: lockFirst, fileContentChangeBehavior: same ? "RESET_APPROVAL" : "NO_APPROVAL_ACTION", leafenWithoutAccess: without || undefined,
      });
      closeDialog();
      onSent();
    } catch (error) {
      setBusy(false);
      if (error instanceof ApiError && error.reason === "reviewerNeedsAccess") return setShut(chips.filter((chip) => error.about.includes(keyOf(chip))));
      fail(error);
    }
  };
  if (shut) return <ApprovalAccess file={file} people={shut} busy={busy} onBack={() => setShut(null)} onSend={send} />;
  return (
    <Dialog
      title={<span className="approval-title"><Icon name="initials" size={24} /> {t("approval.title")}</span>} wide="approval"
      actions={
        <>
          <Feedback />
          <button className="text-button" onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button className="share-pill filled" disabled={busy || !chips.length} onClick={() => void send()}>
            {t("approval.send")}
          </button>
        </>
      }
    >
      <PeopleField label={t("approval.reviewers")} chips={chips} onChips={setChips} groups={false} self typed />
      <p className="approval-must">{t("approval.allMust")}</p>
      <MessageField label={t("approval.message")} value={message} onChange={setMessage} />
      <DueButton pill value={due} onPick={setDue} />
      <Check checked={lockFirst} onChange={setLockFirst} label={t("approval.lockFirst")} />
      <Check checked={same} onChange={setSame} label={t("approval.sameContent")} />
      <p className="approval-note">
        <Icon name="initials" size={20} /> <span>{t("approval.note")}</span>
      </p>
    </Dialog>
  );
}
