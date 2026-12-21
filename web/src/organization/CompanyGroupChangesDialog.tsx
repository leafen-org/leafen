import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { TFunction } from "i18next";

import type { CompanyGroup } from "@/enterpriseSAMLWire.generated";
import type { CompanyGroupChange, CompanyGroupChangeKind, CompanyGroupChangeSource } from "@/enterpriseSCIMWire.generated";
import dialogs from "@/components/settings/DeveloperSettings.module.css";
import { SettingsFormDialog } from "@/components/settings/SettingsFormDialog";
import { ListNotice } from "@/components/settings/SettingsRowNotice";
import { displayDateTime } from "@/lib/displayDate";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import css from "./enterprise/ssoDirectory.module.css";
import { ssoConnectionsApi } from "./ssoConnectionsApi";

const changeWords: Record<CompanyGroupChangeKind, string> = {
  made: "ssoDirectory.changeMade",
  renamed: "ssoDirectory.changeRenamed",
  deleted: "ssoDirectory.changeDeleted",
  joined: "ssoDirectory.changeJoined",
  left: "ssoDirectory.changeLeft",
  taken_over: "ssoDirectory.changeTakenOver",
};

const sourceWords: Record<CompanyGroupChangeSource, string> = {
  scim: "ssoDirectory.byScim",
  claim: "ssoDirectory.byClaim",
  admin: "ssoDirectory.byAdministrator",
  expiry: "ssoDirectory.byExpiry",
};

const called = (name: string | undefined, email: string | undefined, t: TFunction) =>
  (name && email ? `${name} · ${email}` : name || email) || t("auditUnknownPerson");

/** What changed a company group, newest first, a window at a time: who came on it and who went, when, and by what. */
export function CompanyGroupChangesDialog({ session, group, onClose }: { session: Session; group: CompanyGroup; onClose: () => void }) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const [changes, setChanges] = useState<CompanyGroupChange[] | null>(null);
  const [next, setNext] = useState("");
  const [failed, setFailed] = useState("");
  const [busy, setBusy] = useState(false);
  const doneRef = useRef<HTMLButtonElement>(null);
  const read = useCallback(async (cursor: string, signal?: AbortSignal) => {
    setBusy(true);
    try {
      const window = await ssoConnectionsApi.readGroupChanges(session, group.id, cursor, signal);
      setChanges((shown) => cursor ? [...(shown ?? []), ...window.changes] : window.changes);
      setNext(window.nextCursor ?? "");
      setFailed("");
    } catch (error) {
      if (!signal?.aborted) setFailed(settingsErrorMessage(error, t("ssoDirectory.changesReadFailed")));
    } finally {
      setBusy(false);
    }
  }, [session, group.id, t]);
  useEffect(() => {
    const controller = new AbortController();
    void read("", controller.signal);
    return () => controller.abort();
  }, [read]);
  return (
    <SettingsFormDialog title={t("ssoDirectory.changesTitle", { name: group.name })} busy={false} wide initialFocus={doneRef} onClose={onClose}>
      <div className={dialogs.dialogBody} data-company-group-changes={group.id}>
        {failed ? <ListNotice role="alert" onRetry={() => void read(changes ? next : "")}>{failed}</ListNotice> : null}
        {changes?.length ? (
          <ul className={css.changes}>
            {changes.map((change) => (
              <li key={change.id} data-company-group-change={change.change}>
                <span>{t(changeWords[change.change], { person: called(change.userName, change.userEmail, t), name: change.detail })}</span>
                <small>{[displayDateTime(change.createdAt), t(sourceWords[change.source]),
                  ...(change.actorId ? [called(change.actorName, change.actorEmail, t)] : [])].join(" · ")}</small>
              </li>
            ))}
          </ul>
        ) : failed ? null : <p className={dialogs.dialogNote} aria-busy={changes === null || undefined}>
          {changes ? t("ssoDirectory.noChanges") : t("serverSSO.reading")}</p>}
        <div className={dialogs.dialogActions}>
          {next ? <button type="button" className={dialogs.cancel} disabled={busy} data-company-group-changes-more
            onClick={() => void read(next)}>{t("ssoDirectory.earlierChanges")}</button> : null}
          <button ref={doneRef} type="button" className={dialogs.primary} onClick={onClose}>{t("common:actions.done")}</button>
        </div>
      </div>
    </SettingsFormDialog>
  );
}
