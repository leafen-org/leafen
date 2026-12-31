import { type FormEvent, useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { ReadFailed } from "@/components/ReadFailed";
import dialogs from "@/components/settings/DeveloperSettings.module.css";
import { SettingsFormDialog } from "@/components/settings/SettingsFormDialog";
import local from "@/components/settings/SettingsRows.module.css";
import type { LegalHold, LegalHoldDetail, LegalHoldScopeInput, LegalHoldTarget } from "@/enterpriseLegalHoldWire.generated";
import { displayDateTime } from "@/lib/displayDate";
import type { EnterpriseActionRunner, EnterpriseSettingsService } from "@/lib/enterpriseSettingsAdapter";
import { joinSentences } from "@/lib/sentenceGap";
import { EnterpriseActionFeedback, type EnterpriseActionResult } from "./EnterpriseActionFeedback";
import own from "./EnterpriseLegalHolds.module.css";
import { EnterpriseScopePicker, type EnterpriseScopeChoice, type EnterpriseScopeKind } from "./EnterpriseScopePicker";
import type { EvidenceExport } from "./evidenceExport";
import { EvidenceUnread } from "./EvidenceUnread";

// Each kind a hold covers: where its IDs and its names are, and what its list is called.
const KINDS: Record<EnterpriseScopeKind, { ids: "workspaceIds" | "pageIds" | "userIds"; named: "workspaces" | "pages" | "people"; label: string }> = {
  workspace: { ids: "workspaceIds", named: "workspaces", label: "enterpriseWorkspaces" },
  page: { ids: "pageIds", named: "pages", label: "enterprisePages" },
  custodian: { ids: "userIds", named: "people", label: "enterpriseCustodians" },
};
const EACH = Object.keys(KINDS) as EnterpriseScopeKind[];
type Chosen = Record<EnterpriseScopeKind, EnterpriseScopeChoice[]>;

/**
 * A legal hold opened: what it keeps, by name, who started it and when, more
 * put in or some taken out while it holds, and evidence made of just what it
 * keeps. One released is read only, as is what a hold of the whole
 * organization covers.
 */
export function EnterpriseLegalHoldWindow({ hold, organizationId, workspaces, busy, result, runAction, service, evidence, onChanged, onClose }: {
  hold: LegalHold;
  organizationId: string;
  workspaces: readonly { id: string; name: string }[];
  busy: string;
  result: EnterpriseActionResult;
  runAction: EnterpriseActionRunner;
  service: EnterpriseSettingsService;
  evidence: EvidenceExport | null;
  onChanged(hold: LegalHold): void;
  onClose(): void;
}) {
  const { t } = useTranslation(["workspaceSettingsDialog", "common"]);
  const closeRef = useRef<HTMLButtonElement>(null);
  const [detail, setDetail] = useState<LegalHoldDetail | null>(null);
  const [failed, setFailed] = useState(false);
  const [chosen, setChosen] = useState<Chosen>({ workspace: [], page: [], custodian: [] });
  const action = `hold:${hold.id}`;

  const choiceOf = useCallback((kind: EnterpriseScopeKind, target: LegalHoldTarget): EnterpriseScopeChoice => {
    const gone = !target.name && !target.workspaceName;
    const label = target.name || (kind === "custodian" ? t("auditUnknownPerson") : gone ? t("auditTargetGone") : t("auditUntitled"));
    const within = [workspaces.length > 1 ? target.workspaceName : "", target.inTrash ? t("enterpriseHoldInTrash") : ""].filter(Boolean).join(" · ");
    return { id: target.id, label, within: within || undefined };
  }, [t, workspaces.length]);
  const show = useCallback((next: LegalHoldDetail) => {
    setDetail(next);
    setChosen({
      workspace: next.workspaces.map((target) => choiceOf("workspace", target)),
      page: next.pages.map((target) => choiceOf("page", target)),
      custodian: next.people.map((target) => choiceOf("custodian", target)),
    });
  }, [choiceOf]);
  const [turn, setTurn] = useState(0);
  const runRef = useRef(runAction);
  runRef.current = runAction;
  useEffect(() => {
    let shown = true;
    setFailed(false);
    void runRef.current(`${action}:read`, (context) => service.readLegalHold(context, hold.id)).then((next) => {
      if (!shown) return;
      if (next) show(next);
      else setFailed(true);
    });
    return () => { shown = false; };
  }, [action, hold.id, service, show, turn]);

  const editable = detail?.hold.status === "active" && !detail.hold.scope.all;
  // What is new and what was taken out; a hold of very many names some of them only, and the rest stay.
  const changes = EACH.map((kind) => {
    const before = new Set(detail?.hold.scope[KINDS[kind].ids] ?? []), now = new Set(chosen[kind].map(({ id }) => id));
    return {
      kind, add: [...now].filter((id) => !before.has(id)),
      remove: (detail?.[KINDS[kind].named] ?? []).map(({ id }) => id).filter((id) => !now.has(id)), left: before.size,
    };
  });
  const taken = changes.reduce((sum, { remove }) => sum + remove.length, 0), added = changes.reduce((sum, { add }) => sum + add.length, 0);
  const empty = changes.reduce((sum, { left }) => sum + left, 0) - taken + added === 0;
  const input = (part: "add" | "remove") => Object.fromEntries(
    changes.filter((change) => change[part].length).map((change) => [KINDS[change.kind].ids, change[part]]),
  ) as LegalHoldScopeInput;
  const save = async (event: FormEvent) => {
    event.preventDefault();
    const next = await runAction(action, (context) => service.changeLegalHoldScope(context, hold.id, {
      ...(added ? { add: input("add") } : {}), ...(taken ? { remove: input("remove") } : {}),
    }));
    if (!next) return;
    show(next);
    onChanged(next.hold);
  };
  const busyHere = busy.startsWith(action);
  const by = (name: string, at: number) => `${name || t("auditUnknownPerson")} · ${displayDateTime(at)}`;
  return (
    <SettingsFormDialog title={hold.name} busy={busyHere} wide initialFocus={closeRef} onClose={onClose}>
      <form className={dialogs.dialogBody} onSubmit={(event) => void save(event)} data-legal-hold-window={hold.id}>
        <dl className={own.facts}>
          <dt>{t("enterpriseReason")}</dt><dd>{hold.reason}</dd>
          <dt>{t("enterpriseHoldStarted")}</dt><dd data-legal-hold-started>{detail ? by(detail.createdByName, hold.createdAt) : displayDateTime(hold.createdAt)}</dd>
          {hold.releasedAt ? (
            <><dt>{t("enterpriseHoldReleased")}</dt><dd data-legal-hold-ended>{detail ? by(detail.releasedByName, hold.releasedAt) : displayDateTime(hold.releasedAt)}</dd></>
          ) : null}
        </dl>
        {failed ? <ReadFailed message={t("enterpriseHoldReadFailed")} onRetry={() => setTurn((current) => current + 1)} /> : null}
        {hold.scope.all ? <p className={dialogs.dialogNote}>{t("enterpriseHoldCoversAll")}</p> : null}
        {detail ? EACH.filter((kind) => detail.hold.scope[KINDS[kind].ids].length > 0).map((kind) => {
          const more = detail.hold.scope[KINDS[kind].ids].length - detail[KINDS[kind].named].length;
          return (
            <div key={kind} className={own.part} data-legal-hold-targets={kind}>
              {editable ? (
                <EnterpriseScopePicker kind={kind} organizationId={organizationId} workspaces={workspaces} label={t(KINDS[kind].label)}
                  selected={chosen[kind]} onChange={(next) => setChosen((current) => ({ ...current, [kind]: next }))} />
              ) : (
                <>
                  <span>{t(KINDS[kind].label)}</span>
                  <ul className={own.targets}>
                    {chosen[kind].map((choice) => <li key={choice.id}>{choice.label}{choice.within ? <small>{choice.within}</small> : null}</li>)}
                  </ul>
                </>
              )}
              {more > 0 ? <span>{t("auditEvidenceMore", { count: more })}</span> : null}
            </div>
          );
        }) : null}
        {hold.status === "active" ? <p className={dialogs.dialogNote}>{joinSentences([
          t("enterpriseHoldCoversNot"), ...(empty ? [t("enterpriseHoldKeepsOne")] : taken ? [t("enterpriseHoldTakenOut")] : []),
        ])}</p> : null}
        {evidence && hold.status === "active" ? (
          <div className={local.switchRow}>
            <span>{t("enterpriseHoldEvidence")}</span>
            <button type="button" className={local.rowButton} data-legal-hold-evidence disabled={Boolean(busy) || added + taken > 0}
              onClick={() => void evidence.make(`${action}:evidence`, { legalHoldId: hold.id })}>{t("enterpriseExportDiscoveryRun")}</button>
          </div>
        ) : null}
        {evidence ? <EvidenceUnread evidence={evidence} from={`${action}:evidence`} busy={busyHere} /> : null}
        <EnterpriseActionFeedback result={failed ? { ...result, action: "" } : result} actions={[action]} />
        <div className={dialogs.dialogActions}>
          <button ref={closeRef} type="button" className={dialogs.cancel} disabled={busyHere} onClick={onClose}>{t("common:actions.close")}</button>
          {editable ? (
            <button type="submit" className={dialogs.primary} data-legal-hold-save disabled={busyHere || added + taken === 0 || empty}>{t("enterpriseSave")}</button>
          ) : null}
        </div>
      </form>
    </SettingsFormDialog>
  );
}
