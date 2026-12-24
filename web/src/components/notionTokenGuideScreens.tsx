import type { ReactNode } from "react";
import { GuideCaret, GuideCursor, GuideWindowBar } from "./guide/GuideParts";
import { Capabilities, ContentAccess, TokenCopy } from "./notionTokenGuideConnection";
import { leafenScopeScreen, leafenTokenScreen, type LeafenImportWords } from "./notionTokenGuideLeafen";
import { NewBadge, NotionShell, type NotionTokenGuideWords } from "./notionTokenGuideShell";
import { styles } from "./notionTokenGuideStyles";
import { nameInitial } from "@/lib/nameInitial";

export type { NotionTokenGuideWords } from "./notionTokenGuideShell";

/** One screen of the guide, and how long it plays when not the usual 3 seconds. */
export type NotionTokenGuideScreen = { picture: ReactNode; durationMs?: number };

// The eight screens of the Notion token guide, in the order of the import
// screen's steps (importDialog:notionSteps): Leafen's token step, Notion's
// developer tools (Developer connections), the new-connection dialog, the
// connection's content access with its page picker, its capabilities, its
// configuration with the token, then Leafen again for the token and what to
// move. Each is a CSS replica of the real screen as Notion draws it now
// (Notion's own app shell with its sidebar; pill tabs; the page picker
// opened from "편집 권한"), with its cursor's path.
export function notionTokenGuideScreens(M: NotionTokenGuideWords, L: LeafenImportWords): NotionTokenGuideScreen[] {
  return [
    { picture: leafenTokenScreen(M, L, "open") },
    {
      picture: (
        <>
          <GuideWindowBar title={M.url} />
          <NotionShell M={M}>
            <DeveloperConnections M={M} cursor />
          </NotionShell>
        </>
      ),
    },
    {
      picture: (
        <>
          <GuideWindowBar title={M.url} />
          <NotionShell M={M}>
            <DeveloperConnections M={M} />
          </NotionShell>
          <NewConnectionDialog M={M} />
        </>
      ),
      durationMs: 3600,
    },
    { picture: <ContentAccess M={M} />, durationMs: 3800 },
    { picture: <Capabilities M={M} />, durationMs: 3400 },
    { picture: <TokenCopy M={M} /> },
    { picture: leafenTokenScreen(M, L, "paste") },
    { picture: leafenScopeScreen(M, L) },
  ];
}

/** The developer tools' Developer connections tab, before the new connection is there. */
function DeveloperConnections({ M, cursor = false }: { M: NotionTokenGuideWords; cursor?: boolean }) {
  return (
    <>
      <strong className={styles.pageTitle}>{M.devTools}</strong>
      <div className={styles.pillTabs}>
        {M.topTabs.map((tab, index) => (
          <span key={tab} data-active={index === 2 ? "true" : undefined}>
            {tab}
            {index === 1 ? <em className={styles.navBadge}>{M.workersBadge}</em> : null}
          </span>
        ))}
      </div>
      {/* The note over the list: an OAuth connection shows only in the workspace it was made in. */}
      <div className={styles.listNote}>
        <i aria-hidden="true">ⓘ</i>
        <span className={styles.listNoteText}>
          <strong>{M.oauthNote}</strong>
          <span>{M.oauthNoteMore}</span>
        </span>
        <i aria-hidden="true">✕</i>
      </div>
      <div className={styles.devToolbar}>
        <span className={styles.toolbarIcon} aria-hidden="true">≡</span>
        <span className={styles.toolbarIcon} aria-hidden="true">⌕</span>
        <span className={styles.notionPrimary}>
          + {M.newConnection}
          {cursor ? <GuideCursor path={[{ at: 500, x: -187, y: 133 }, { at: 1300, x: 0, y: 0 }]} clickAt={2050} /> : null}
        </span>
      </div>
      <div className={styles.devTableHead}>
        {M.listColumns.map((column, index) => (
          <span key={column}>
            {column}
            {index === M.listColumns.length - 1 ? " ↓" : null}
          </span>
        ))}
      </div>
      {/* Rows: the name over what the connection may do, the kind of token over
          the workspace it is for, its owner, the day it was made. */}
      {["68%", "54%"].map((width) => (
        <div key={width} className={styles.devRow} aria-hidden="true">
          <span className={styles.rowMain}>
            <i className={styles.integrationAvatar} />
            <span className={styles.rowText}>
              <span className={styles.skeletonLine} style={{ width }} />
              <span className={styles.skeletonLine} style={{ width: "86%" }} />
            </span>
          </span>
          <span className={styles.rowText}>
            <span className={styles.skeletonLine} style={{ width: "50%" }} />
            <span className={styles.skeletonLine} style={{ width: "80%" }} />
          </span>
          <span className={styles.rowMain}>
            <i className={styles.ownerAvatar} />
            <span className={styles.skeletonLine} style={{ width: "55%" }} />
          </span>
          <span className={styles.skeletonLine} style={{ width: "70%" }} />
        </div>
      ))}
    </>
  );
}

/**
 * "신규 연결": the name typed, the workspace it is made in, the API token
 * kept, the token's expiry left at "만료일 없음" (the pointer stops on it),
 * Create pressed.
 */
function NewConnectionDialog({ M }: { M: NotionTokenGuideWords }) {
  return (
    <div className={styles.modalBackdrop}>
      <div className={styles.notionModal}>
        <div className={styles.modalHead}>
          <strong>{M.modalTitle}</strong>
          <span aria-hidden="true">✕</span>
        </div>
        <p className={styles.modalLead}>{M.modalLead}</p>
        <span className={styles.fieldLabel}>{M.nameLabel}</span>
        <span className={`${styles.notionInput} ${styles.typedInput}`}>
          {M.integrationName}
          <GuideCaret />
        </span>
        <span className={styles.fieldLabel}>{M.devWorkspace}</span>
        <span className={`${styles.notionInput} ${styles.typedInput}`}>
          <i className={styles.wsMiniChip} aria-hidden="true">{nameInitial(M.workspaceName, { asWritten: true })}</i>
          <span className={styles.cellText}>{M.workspaceName}</span>
        </span>
        <span className={styles.fieldNote}>{M.devWorkspaceNote}</span>
        <span className={styles.fieldLabel}>{M.authMethod}</span>
        <div className={`${styles.authOption} ${styles.authOptionSelected}`}>
          <span className={styles.radioDot} aria-hidden="true" />
          <span className={styles.authText}>
            <strong>{M.apiToken}</strong>
            <span>{M.apiTokenDesc}</span>
          </span>
        </div>
        <div className={styles.authOption}>
          <span className={styles.radioDot} aria-hidden="true" />
          <span className={styles.authText}>
            <strong>{M.oauth}</strong>
            <span>{M.oauthDesc}</span>
          </span>
        </div>
        <div className={styles.expiryRow}>
          <span className={styles.authText}>
            <strong>
              {M.tokenExpiry} <NewBadge M={M} />
            </strong>
            <span>{M.tokenExpiryDesc}</span>
          </span>
          <span className={styles.expiryValue} data-guide-target="tokenExpiry">{M.noExpiration} ⌄</span>
        </div>
        <div className={styles.modalFooter}>
          <span>{M.terms}</span>
          <span className={styles.notionPrimary}>
            {M.createButton}
            <GuideCursor
              clickAt={2650}
              path={[
                { at: 400, x: -217, y: -190 },
                { at: 1200, on: "tokenExpiry", x: 2, y: 1 },
                { at: 1800, on: "tokenExpiry", x: 2, y: 1 },
                { at: 2450, x: 0, y: 0 },
              ]}
            />
          </span>
        </div>
      </div>
    </div>
  );
}
