import { Suspense, useId, useRef, useState } from "react";
import { writeUncertainMark } from "@/lib/settingsErrors";
import { lazyScreen } from "@/lib/lazyScreen";
import { useTranslation } from "react-i18next";
import { ErrorBoundary } from "@/components/ErrorBoundary";
import { WorkspaceIconGlyph, workspaceIconKind, workspaceIconLetter } from "@/components/page/PageIcon";
import { PageIconPicker } from "@/components/page/PageIconPicker";
import { keptIconPicture, keptIconUploadTarget } from "@/components/teamspace/KeptIconGlyph";
import { keyCameLast } from "@/lib/lastPress";
import type { Session, Workspace } from "@/types";
import { normalizeWorkspaceSlug, workspaceUrlPrefix } from "./workspaceSettingsOverviewModel";
import { WorkspaceAllowedEmailDomains } from "./WorkspaceAllowedEmailDomains";
import { WorkspaceEmailDigestSettings } from "./WorkspaceEmailDigestSettings";
import { WorkspaceLandingPage } from "./WorkspaceLandingPage";
import { WorkspaceMoveSetting } from "./WorkspaceMoveSetting";
import { WorkspacePageViewAnalytics } from "./WorkspacePageViewAnalytics";
import { WorkspacePeopleProfileSettings } from "./WorkspacePeopleProfileSettings";
import { WorkspacePeopleCsvExport } from "./WorkspacePeopleCsvExport";
import { styles } from "./workspaceSettingsOverviewStyles";
import general from "./WorkspaceGeneral.module.css";
import { Copy } from "@/icons/leafen";
import { IconTipButton } from "@/components/IconTipButton";
import { copyText } from "@/lib/copyText";
import { useOptionalProductToast } from "@/lib/productToast";
import idStyles from "./WorkspaceIdRow.module.css";
import { workspaceMembershipBounds } from "@/workspaceMembershipWire.generated";
import { useWorkspaceSettingsOverview } from "./useWorkspaceSettingsOverview";
import { useSettingsUnsaved, type SettingsSaveWords } from "./settingsUnsaved";
import { fieldEnter, fieldEscape, imeComposing } from "@/lib/fieldKeyBoundary";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { WorkspaceDeleteRow } from "./WorkspaceDeleteRow";
import { WorkspaceLeaveRow } from "./WorkspaceLeaveRow";
import { GuideInlineLink } from "@/components/GuideHelp";

const WorkspaceExportDialog = lazyScreen(() =>
  import("@/components/WorkspaceExportDialog").then(({ WorkspaceExportDialog }) => ({
    default: WorkspaceExportDialog,
  })),
);

const NAME_SAVE_WORDS: SettingsSaveWords = {
  message: "workspaceSettingsDialog:workspaceNameLeave",
  save: "workspaceSettingsDialog:workspaceNameLeaveSave",
  discard: "workspaceSettingsDialog:workspaceNameLeaveDiscard",
};
const URL_SAVE_WORDS: SettingsSaveWords = { ...NAME_SAVE_WORDS, message: "workspaceSettingsDialog:workspaceUrlLeave" };

export function WorkspaceSettingsOverview({
  session,
  workspace,
  workspaces,
  canManageWorkspace,
  onWorkspaceChange,
  onWorkspaceDeleted,
  onOpenPage,
  onNavigate,
  onWorkspaceRefresh,
}: {
  session: Session;
  workspace: Workspace;
  workspaces: Workspace[];
  canManageWorkspace: boolean;
  onWorkspaceChange: (workspace: Workspace) => void;
  onWorkspaceDeleted: (workspaceId: string) => void | Promise<void>;
  /** Leaves the settings for a page, as a landing page just made opens. */
  onOpenPage?: (pageId: string) => void;
  /** Closes the settings window on another of the app's addresses. */
  onNavigate?: (path: string) => void;
  onWorkspaceRefresh: () => Promise<void>;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [iconPickerOpen, setIconPickerOpen] = useState(false);
  const [exportOpen, setExportOpen] = useState(false);
  const iconButtonRef = useRef<HTMLButtonElement>(null);
  const exportButtonRef = useRef<HTMLButtonElement>(null);
  const workspaceSectionId = useId();
  const domainStatusId = useId();
  const iconLabelId = useId();
  const nameId = useId();
  const urlId = useId();
  // A phone has 위험 구역 on its long screen (SettingsPhoneScreen.tsx).
  const { phone } = useSidebarLayout(true);
  const overview = useWorkspaceSettingsOverview({
    session,
    workspace,
    workspaces,
    canManageWorkspace,
    onWorkspaceChange,
    onWorkspaceDeleted,
    message: t,
  });
  // A name typed and not saved stays in its field until saved from its button
  // (not by Enter or leaving the field); closing the settings
  // asks whether to save it first, and so does moving to
  // another section, which drops the field.
  const nameUnsaved = canManageWorkspace && overview.name.trim() !== "" && overview.name !== workspace.name;
  useSettingsUnsaved(nameUnsaved, undefined, undefined, { words: NAME_SAVE_WORDS, run: overview.saveName });
  // The workspace's address is saved the same way, from its own button, its
  // "변경 사항 저장", which
  // stays dimmed until the address differs; Enter presses that button rather than saving
  // out of sight, and leaving the field keeps what was typed.
  const domainUnsaved = canManageWorkspace && !overview.domainBusy
    && normalizeWorkspaceSlug(overview.domain) !== (workspace.domain ?? "");
  useSettingsUnsaved(domainUnsaved, undefined, undefined, { words: URL_SAVE_WORDS, run: overview.saveDomain });
  const workspaceUrlPrefixValue = workspaceUrlPrefix();

  // Closed, the icon picker gives its button the keys back. Escape on one
  // pressed open leaves the page's body focused with no ring, a typed letter
  // landing nowhere; opened from the keys, Escape
  // still gives its button the keys back.
  const iconOpenedByKey = useRef(false);
  function closeIconPicker(restore = true) {
    setIconPickerOpen(false);
    if (restore) window.requestAnimationFrame(() => iconButtonRef.current?.focus());
  }
  const escapeIconPicker = () => closeIconPicker(iconOpenedByKey.current);

  // In these groups: 워크스페이스 설정 ·
  // 허용된 이메일 도메인 · 내보내기 · 애널리틱스 · 사람 · 위험 구역 · 워크스페이스 ID.
  // A save that failed is told under its own control, not above the section:
  // a box there moved what was pressed.
  const failure = (at: "name" | "icon" | "landing") => overview.workspaceError && overview.workspaceErrorAt === at
    ? <div className={general.message} data-tone="error" role="alert" {...writeUncertainMark(overview.workspaceError)}>{overview.workspaceError}</div> : null;
  const exportWords = t("exportWorkspaceContentDesc", { workspace: workspace.name || t("untitledWorkspace") });
  return (
    <>
      <section id="workspace" className={styles.section} aria-labelledby={workspaceSectionId}>
        <div id={workspaceSectionId} className={styles.sectionTitle}>{t("workspaceSectionTitle")}</div>
        {/* The name, then its icon, each over its words and above its control. */}
        <div className={general.stacked}>
          <label htmlFor={nameId}>{t("workspaceNameField")}</label>
          <p>{t("workspaceNameHint", { count: workspaceMembershipBounds.creationNameRunes })}</p>
          <div className={general.box}>
            <input
              id={nameId}
              value={overview.name}
              maxLength={workspaceMembershipBounds.creationNameRunes}
              disabled={!canManageWorkspace}
              onChange={(event) => overview.setName(event.target.value)}
            />
            {/* Saved only from here, not by Enter or leaving the field (nameUnsaved). */}
            {canManageWorkspace && overview.name.trim() && overview.name !== workspace.name
              ? <button type="button" className={general.boxSave} onClick={() => void overview.saveName()}>{t("saveName")}</button> : null}
          </div>
          {failure("name")}
        </div>

        <div className={general.stacked}>
          <label htmlFor={urlId}>{t("workspaceUrlField")}</label>
          <div className={general.box} data-field-box dir="ltr" data-invalid={overview.domainError ? "true" : undefined} data-busy={overview.domainBusy ? "true" : undefined}>
            <span title={workspaceUrlPrefixValue}>{workspaceUrlPrefixValue}</span>
            <input
              id={urlId}
              value={overview.domain}
              aria-describedby={overview.domainError || overview.domainBusy ? domainStatusId : undefined}
              aria-invalid={overview.domainError ? "true" : undefined}
              disabled={!canManageWorkspace || overview.domainBusy}
              spellCheck={false}
              placeholder={t("placeholderWorkspaceName")}
              onChange={(event) => {
                overview.setDomain(event.target.value);
                if (overview.domainError) overview.setDomainError("");
              }}
              onKeyDown={(event) => {
                if (imeComposing(event)) return;
                if (fieldEnter(event) && domainUnsaved) {
                  event.preventDefault();
                  void overview.saveDomain();
                }
              }}
            />
            {/* Saved from here (and by Enter, which presses it), as the name is (domainUnsaved). */}
            {domainUnsaved
              ? <button type="button" className={general.boxSave} data-workspace-url-save onClick={() => void overview.saveDomain()}>{t("saveName")}</button> : null}
          </div>
          {overview.domainError ? (
            <div id={domainStatusId} className={general.message} data-tone="error" role="alert">{overview.domainError}</div>
          ) : overview.domainBusy ? (
            <div id={domainStatusId} className={general.message}>{t("workspaceUrlSaving")}</div>
          ) : null}
        </div>

        <div className={general.stacked} role="group" aria-labelledby={iconLabelId}>
          <strong id={iconLabelId}>{t("iconField")}</strong>
          <p>{t("workspaceIconHint")}</p>
          <div
            className={styles.iconPickerWrap}
            onKeyDown={(event) => {
              if (!fieldEscape(event) || !iconPickerOpen) return;
              event.preventDefault();
              event.stopPropagation();
              escapeIconPicker();
            }}
          >
            <button
              ref={iconButtonRef}
              type="button"
              className={general.iconBox}
              data-workspace-icon={workspaceIconKind(overview.icon)}
              data-waiting-note={overview.iconNote}
              aria-haspopup="dialog"
              aria-expanded={iconPickerOpen}
              aria-label={t("ariaChangeWorkspaceIcon")}
              disabled={!canManageWorkspace}
              onClick={() => { iconOpenedByKey.current = keyCameLast(); setIconPickerOpen((current) => !current); }}
            >
              {overview.icon.trim() ? <WorkspaceIconGlyph icon={overview.icon} size={64} fallback="" />
                : <span className={general.iconLetter} data-workspace-icon-letter>{workspaceIconLetter(workspace.name)}</span>}
            </button>
            {iconPickerOpen ? (
              <PageIconPicker
                placement="inline" current={overview.icon}
                returnFocusFromKeysOnly
                uploadTarget={keptIconUploadTarget(workspace.id, "workspace")}
                onPick={(icon) => { void overview.updateIcon(icon); closeIconPicker(); }}
                onPickBuiltInIcon={(icon) => { void overview.updateIcon(icon); closeIconPicker(); }}
                onPickImage={(value) => {
                  const picture = keptIconPicture(value);
                  if (!picture) return;
                  void overview.updateIcon(picture);
                  closeIconPicker();
                }}
                onRemove={() => { void overview.updateIcon(""); closeIconPicker(); }}
                onClose={() => (keyCameLast() ? escapeIconPicker() : closeIconPicker())}
              />
            ) : null}
          </div>
          {failure("icon")}
        </div>

        <WorkspaceLandingPage session={session} workspace={workspace} canManage={canManageWorkspace}
          onChoose={overview.updateLandingPage} onOpenPage={onOpenPage} />
        {failure("landing")}
      </section>

      {/* Whether its members get its digest emails, between its own settings and its allowed
          domains. */}
      {canManageWorkspace ? (
        <section className={styles.section} aria-label={t("emailDigestsSectionTitle")}>
          <div className={styles.sectionTitle}>{t("emailDigestsSectionTitle")}</div>
          <WorkspaceEmailDigestSettings session={session} workspace={workspace} />
        </section>
      ) : null}

      {canManageWorkspace ? (
        <section className={styles.section} aria-label={t("allowedEmailDomainsTitle")}>
          <div className={styles.sectionTitle}>{t("allowedEmailDomainsTitle")}</div>
          <WorkspaceAllowedEmailDomains session={session} workspaceId={workspace.id} />
        </section>
      ) : null}

      {/* The workspace's content exports from here, in
          "일반", then its members and guests as CSV;
          only its owner exports them. Its button reads
          "내보내기", the name of the window it opens. */}
      {canManageWorkspace ? (
        <section className={styles.section} aria-label={t("exportTitle")} data-workspace-export>
          <div className={styles.sectionTitle}>{t("exportTitle")}</div>
          <div className={styles.securityRow}>
            <div className={styles.securityInstruction}>
              <strong>{t("exportWorkspaceContent")}</strong>
              <span>{exportWords}<GuideInlineLink place="exporting" after={exportWords} /></span>
            </div>
            <button
              ref={exportButtonRef}
              type="button"
              className={styles.secondaryButton}
              onClick={() => setExportOpen(true)}
            >
              {t("exportTitle")}
            </button>
          </div>
          <WorkspacePeopleCsvExport session={session} workspace={workspace} />
        </section>
      ) : null}
      {/* Moving the workspace to another Leafen server, or one here
          (workspace_move_in.go, workspace_move_out.go); its owner moves it. */}
      {canManageWorkspace ? <WorkspaceMoveSetting session={session} workspace={workspace} /> : null}
      {exportOpen ? (
        <Suspense fallback={null}>
          <ErrorBoundary scope="workspace-export-dialog">
            <WorkspaceExportDialog
              session={session}
              workspaceId={workspace.id}
              workspaceName={workspace.name}
              onClose={() => setExportOpen(false)}
              onRestoreFocus={() => exportButtonRef.current?.focus()}
            />
          </ErrorBoundary>
        </Suspense>
      ) : null}

      {canManageWorkspace ? (
        <section className={styles.section} aria-label={t("analyticsSectionTitle")}>
          <div className={styles.sectionTitle}>{t("analyticsSectionTitle")}</div>
          <WorkspacePageViewAnalytics session={session} workspace={workspace} onWorkspaceChange={onWorkspaceChange} />
        </section>
      ) : null}

      {canManageWorkspace ? (
        <section className={styles.section} aria-label={t("peopleSectionTitle")}>
          <div className={styles.sectionTitle}>{t("peopleSectionTitle")}</div>
          <WorkspacePeopleProfileSettings session={session} workspace={workspace} />
        </section>
      ) : null}

      {/* An owner leaves here as a member does, above deleting it: one of
          several owners goes; the only one is told another must be made
          owner first (WorkspaceLeaveRow). */}
      {phone ? null : (
        <section className={styles.section} aria-label={t("dangerZoneTitle")}>
          <div className={styles.sectionTitle}>{t("dangerZoneTitle")}</div>
          <WorkspaceLeaveRow session={session} workspace={workspace} onNavigate={onNavigate} onWorkspaceRefresh={onWorkspaceRefresh} />
          <WorkspaceDeleteRow session={session} workspace={workspace} workspaces={workspaces} overview={overview} />
        </section>
      )}

      <WorkspaceIdSection workspaceId={workspace.id} />
    </>
  );
}

/**
 * The workspace's ID, the end of 일반 for everyone:
 * one line — "워크스페이스 ID" for its owner and a guest, "ID" for a member — with the ID and a button that copies it,
 * whose tip asks to click; a copy is told in a toast.
 */
export function WorkspaceIdSection({ workspaceId, member = false }: { workspaceId: string; member?: boolean }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const toast = useOptionalProductToast();
  return (
    <section className={styles.section} aria-label={t("workspaceIdTitle")} data-workspace-id>
      <div className={styles.sectionTitle}>{t("workspaceIdTitle")}</div>
      <div className={idStyles.row}>
        <span className={idStyles.label}>{member ? t("workspaceIdShort") : t("workspaceIdTitle")}</span>
        <span className={idStyles.value}>
          <span className={idStyles.id} data-workspace-id-value>{workspaceId}</span>
          <IconTipButton className={idStyles.copy} label={t("workspaceIdCopy")} tip={t("workspaceIdCopyTip")} data-workspace-id-copy
            onClick={() => void copyText(workspaceId).then((copied) => toast?.notify(t(copied ? "workspaceIdCopied" : "workspaceIdCopyFailed"), copied ? "default" : "error"))}>
            <Copy aria-hidden="true" />
          </IconTipButton>
        </span>
      </div>
    </section>
  );
}
