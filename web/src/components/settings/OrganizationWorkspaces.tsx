import { FormEvent, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { AdministratorServerWorkspace } from "@/administratorWire.generated";
import { formatFileSize } from "@/components/database/files";
import { administratorUserStyles as userStyles } from "@/components/admin/administratorUserManagementStyles";
import buttons from "@/components/admin/AdministratorSettingsPage.module.css";
import { Search } from "@/icons/leafen";
import { nameInitial } from "@/lib/nameInitial";
import { userErrorText } from "@/lib/settingsErrors";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import { EmptyLineReadFailed } from "./SettingsRowNotice";
import { styles } from "./workspaceSettingsOverviewStyles";

const SEARCH_WAIT_MS = 250;

/** A workspace's summary on its row: its owner, members, pages, files and what it stores. */
export function organizationWorkspaceSummary(
  workspace: AdministratorServerWorkspace,
  t: (key: string, options?: Record<string, unknown>) => string,
) {
  return [
    t("workspaceContent.owner", { name: workspace.ownerName || workspace.ownerEmail || workspace.ownerId }),
    t("workspaceContent.members", { count: workspace.memberCount }),
    t("workspaceContent.pagesCount", { count: workspace.pageCount }),
    t("workspaceContent.filesCount", { count: workspace.fileCount }),
    formatFileSize(workspace.storageBytes),
  ].join(" · ");
}

/**
 * 조직's Workspaces: the organization's workspaces by name, each with its
 * owner, members, pages and stored files, found by workspace or owner — for
 * its owner and admins, who see no workspace outside it. What is inside a
 * workspace, its pages and files, is its owners' (사용량's pages and files).
 */
export function OrganizationWorkspaces({ session, organizationId }: { session: Session; organizationId: string }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const { t: tc } = useTranslation("serverConsole");
  const [query, setQuery] = useState("");
  const [applied, setApplied] = useState("");
  const [workspaces, setWorkspaces] = useState<AdministratorServerWorkspace[]>([]);
  const [nextCursor, setNextCursor] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  // A failed read, said where the list shows with a way to read the same window again.
  const [error, setError] = useState("");
  const [failedRead, setFailedRead] = useState<{ search: string; cursor?: string }>({ search: "" });
  const abortRef = useRef<AbortController | null>(null);

  async function load(search: string, cursor?: string) {
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    setLoading(true);
    setError("");
    try {
      const page = await api.organizationWorkspaceDirectory(session, organizationId, { query: search || undefined, cursor }, controller.signal);
      if (controller.signal.aborted) return;
      setWorkspaces((current) => cursor ? [...current, ...page.items] : page.items);
      setNextCursor(page.nextCursor);
      setApplied(search);
    } catch (cause) {
      if (!controller.signal.aborted) {
        setError(userErrorText(cause, t("errLoadWorkspaces")));
        setFailedRead({ search, cursor });
        // A first window that failed leaves nothing of another search's list.
        if (!cursor) { setWorkspaces([]); setNextCursor(null); }
      }
    } finally {
      if (!controller.signal.aborted) setLoading(false);
    }
  }

  useEffect(() => {
    void load("");
    return () => abortRef.current?.abort();
    // The list reads again for another person or organization.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session, organizationId]);

  // The list follows what is typed.
  useEffect(() => {
    const wanted = query.trim();
    if (wanted === applied) return undefined;
    const timer = window.setTimeout(() => void load(wanted), SEARCH_WAIT_MS);
    return () => window.clearTimeout(timer);
    // load reads the state it renders with.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [query, applied]);

  function submit(event: FormEvent) {
    event.preventDefault();
    void load(query.trim());
  }

  return (
    <section className={styles.section} aria-label={t("organizationTabs.workspaces")} data-organization-workspaces>
      <form className={userStyles.memberDirectoryTools} onSubmit={submit}>
        <label className={userStyles.memberSearch}>
          <Search size="small" aria-hidden="true" />
          <input value={query} aria-label={t("ariaSearchOrganizationWorkspaces")} placeholder={t("serverWorkspacesSearchPlaceholder")}
            autoComplete="off" onChange={(event) => setQuery(event.target.value)} />
        </label>
      </form>
      <div className={userStyles.memberList} aria-busy={loading}>
        {workspaces.map((workspace) => (
          <div key={workspace.id} className={userStyles.memberRow} data-organization-workspace-row={workspace.id}>
            <span className={userStyles.memberAvatar} aria-hidden="true">{nameInitial(workspace.name)}</span>
            <span className={userStyles.memberText}>
              <strong {...ownWords()}>{workspace.name}</strong>
              <span className={userStyles.memberMetaWrap}>{organizationWorkspaceSummary(workspace, tc)}</span>
            </span>
          </div>
        ))}
      </div>
      {error ? <EmptyLineReadFailed onRetry={() => void load(failedRead.search, failedRead.cursor)} data-error="true">{error}</EmptyLineReadFailed>
        : !loading && !workspaces.length ? <div className={userStyles.emptyState}>{applied ? t("noSearchResults") : t("noWorkspaces")}</div> : null}
      {nextCursor && !error ? (
        <button type="button" className={buttons.secondaryButton} onClick={() => void load(applied, nextCursor)} disabled={loading}>{t("loadMore")}</button>
      ) : null}
    </section>
  );
}
