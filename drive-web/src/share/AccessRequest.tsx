// A request for access, as whoever may share the item answers it: who asks
// for what — for themselves, or to share with someone else — with what
// words, the role to give, and whether and how they are told.
import { useState } from "react";
import { api, ApiError, type AccessProposal, type DriveFile } from "../api";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { useOrganization } from "./GeneralAccess";
import { Check, Confirm, Face, MessageField, PickButton, ShareWindow, type Pick } from "./parts";
import { roleName, roles } from "./roles";
import { requestLine } from "./ShareDialog";
import { isFolder } from "./sharing";

export function AccessRequest({ file, request, onBack, onAnswered }: { file: DriveFile; request: AccessProposal; onBack: () => void; onAnswered: (granted: boolean) => void }) {
  const { fail } = useDrive();
  const organization = useOrganization();
  const [role, setRole] = useState(request.rolesAndViews[0]?.role ?? "reader");
  const [notify, setNotify] = useState(true);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [outside, setOutside] = useState(false);
  const name = request.requesterDisplayName || request.requesterEmailAddress;
  const answer = async (action: "ACCEPT" | "DENY", asked = false) => {
    setBusy(true);
    setOutside(false);
    try {
      await api.resolveProposal(file.id, request.proposalId, { action, role, notify, message, warnOutside: action === "ACCEPT" && !asked });
      onAnswered(action === "ACCEPT");
    } catch (error) {
      if (error instanceof ApiError && error.reason === "shareOutWarning") setOutside(true);
      else fail(error);
      setBusy(false);
    }
  };
  const picks = roles.map((each): Pick => ({
    label: roleName(each, Boolean(file.driveId)), hint: each === "writer" && isFolder(file) ? t("share.role.writerFolder") : undefined, choice: true, checked: role === each, onPick: () => setRole(each),
  }));
  return (
    <>
      <ShareWindow
        narrow title={t("share.requestTitle")} onBack={onBack}
        foot={
          <>
            <span className="grow" />
            <button className="share-pill deny" disabled={busy} onClick={() => void answer("DENY")}>
              {t("share.deny")}
            </button>
            <button className="share-pill filled" disabled={busy} onClick={() => void answer("ACCEPT")}>
              {t("share.grant")}
            </button>
          </>
        }
      >
        <div className="share-request asked">
          <Face name={name} />
          <div className="share-names">
            <span className="share-name wrap">{requestLine(request)}</span>
            <span className="share-under">{request.requesterEmailAddress}</span>
            {request.requestMessage && <blockquote>{request.requestMessage}</blockquote>}
            <PickButton className="boxed" label={roleName(role, Boolean(file.driveId))} picks={picks} name={t("share.role")} start />
            <div className="share-request-told">
              <Check checked={notify} label={t("share.notifyRequester")} onChange={setNotify} />
              <span className="icon-button small" tabIndex={0} aria-label={t("share.notifyHelp")} data-tip={t("share.notifyHelp")}>
                <Icon name="help" size={18} />
              </span>
            </div>
            {notify && <MessageField value={message} onChange={setMessage} />}
          </div>
        </div>
      </ShareWindow>
      {outside && (
        <Confirm title={t("share.outsideTitle")} yes={t("share.outsideYes")} onNo={() => setOutside(false)} onYes={() => void answer("ACCEPT", true)}>
          <p>{t("share.outsideBody", { who: request.recipientDisplayName || name, organization })}</p>
        </Confirm>
      )}
    </>
  );
}
