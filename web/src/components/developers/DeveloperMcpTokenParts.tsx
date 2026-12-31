import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { listedPageIcon, PageIconGlyph } from "@/components/page/PageIcon";
import { useProductPages } from "@/components/product/productPagesContext";
import { ChevronDown, ChevronRight, FileText, UserIcon } from "@/icons/leafen";
import { chooseMcpTokenPages, type McpTokenSettings } from "@/lib/mcpTokens";
import { listedPageNameKind, untitledPageDisplayTitle } from "@/lib/pageTitle";
import { pagesByIdOf } from "@/lib/pageIndex";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { PendingCheckbox } from "@/components/PendingCheckbox";
import { ConnectionPagesAccessDialog } from "./ConnectionPagesAccessDialog";
import styles from "./DeveloperTools.module.css";
import own from "./InternalConnection.module.css";
import token from "./McpToken.module.css";

/** A checkbox ticked, empty or, for some of its tools, half. */
function Check({ on, of, label, onChange, mark, disabled }: { disabled?: boolean; on: number; of: number; label: string; onChange(next: boolean): void; mark?: string }) {
  const ref = useRef<HTMLInputElement>(null);
  useEffect(() => { if (ref.current) ref.current.indeterminate = on > 0 && on < of; }, [on, of]);
  return <input ref={ref} type="checkbox" className={token.check} checked={of > 0 && on === of} aria-label={label} disabled={disabled}
    data-mcp-token-check={mark} onChange={(event) => onChange(event.currentTarget.checked)} />;
}

/**
 * A tool's name: its MCP
 * name without "notion-", "_" for "-" — notion-get-self is get_self — and
 * Leafen's own leafen_* as they are. Its line saying what it does is keyed
 * by this name.
 */
const shownToolName = (name: string) => name.replace(/^notion-/u, "").replaceAll("-", "_");

/**
 * "도구": "모든 도구" with "도구 N/M개", then
 * a grey row for each of its six groups that opens on its tools, each a box,
 * its name in bold and under it a grey line, in the screen's language, saying
 * what it does. A tool turned off is not offered to the
 * agent; the scope the token holds on the API follows what is left on
 * (mcp_token_tools.go). A token held to pages can't use the tools that can't
 * be held to them: they are drawn faint and left out of the counts, their
 * boxes as they were for when it reaches every page again.
 */
export function McpTokenTools({ settings, onChange }: { settings: McpTokenSettings; onChange(disabledTools: string[]): void }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [open, setOpen] = useState<ReadonlySet<string>>(new Set());
  const tools = settings.toolGroups.flatMap((group) => group.tools);
  const usable = (list: typeof tools) => list.filter((tool) => !tool.closed);
  const count = (list: typeof tools) => usable(list).filter((tool) => tool.enabled).length;
  const names = (list: typeof tools) => usable(list).map((tool) => tool.name);
  const closed = usable(tools).length < tools.length;
  // What the change turns on or off, the rest as it is.
  const set = (changed: readonly string[], enabled: boolean) => onChange(tools
    .filter((tool) => (changed.includes(tool.name) ? !enabled : !tool.enabled)).map((tool) => tool.name));
  return (
    <section className={styles.card} data-mcp-token-card="tools">
      <h2 className={styles.cardTitle}>{t("developerTools.mcpToken.tools")}</h2>
      <p className={`${styles.description} ${own.description}`}>{t("developerTools.mcpToken.toolsDescription")}</p>
      {closed ? <p className={own.note} data-mcp-token-tools-closed>{t("developerTools.mcpToken.toolsClosedNote")}</p> : null}
      <label className={token.allRow}>
        <Check on={count(tools)} of={usable(tools).length} label={t("developerTools.mcpToken.allTools")} mark="all"
          onChange={(next) => set(names(tools), next)} />
        <span>{t("developerTools.mcpToken.allTools")}</span>
        <strong className={token.count}>{t("developerTools.mcpToken.toolCount", { on: count(tools), count: tools.length })}</strong>
      </label>
      {settings.toolGroups.map((group) => {
        const expanded = open.has(group.id);
        const label = t(`developerTools.mcpToken.group.${group.id}`);
        return (
          <div key={group.id} className={token.group} data-mcp-token-group={group.id}>
            <div className={token.groupRow}>
              <button type="button" className={token.chevron} aria-expanded={expanded} aria-label={label}
                onClick={() => setOpen((current) => { const next = new Set(current); if (expanded) next.delete(group.id); else next.add(group.id); return next; })}>
                {expanded ? <ChevronDown size="micro" aria-hidden="true" /> : <ChevronRight size="micro" aria-hidden="true" />}</button>
              <Check on={count(group.tools)} of={usable(group.tools).length} label={label} mark={group.id}
                disabled={!usable(group.tools).length} onChange={(next) => set(names(group.tools), next)} />
              <span className={token.groupName}>{label}</span>
              <span className={token.groupCount}>{t("developerTools.mcpToken.toolCount", { on: count(group.tools), count: group.tools.length })}</span>
            </div>
            {expanded ? <div className={token.toolList}>
              {group.tools.map((tool) => {
                const name = shownToolName(tool.name);
                const text = t(`developerTools.mcpToken.toolText.${name}`, { defaultValue: "" });
                return (
                  <label key={tool.name} className={token.toolRow} data-mcp-token-tool={tool.name} data-closed={tool.closed || undefined}>
                    <input type="checkbox" className={token.check} checked={tool.enabled && !tool.closed} disabled={tool.closed} onChange={(event) => set([tool.name], event.currentTarget.checked)} />
                    <span className={token.toolText}>
                      <strong>{name}</strong>
                      {text ? <small>{text}</small> : null}
                    </span>
                  </label>
                );
              })}
            </div> : null}
          </div>
        );
      })}
    </section>
  );
}

/**
 * "콘텐츠 사용 권한": what the token reaches,
 * "편집 권한" to choose pages, and who may change that — with "모든 페이지"
 * at its top, on for a new token:
 * every page its person reads, later ones too. Off, or once a page is
 * chosen, it reaches the chosen pages and those under them, none chosen
 * reaching no page; the pages chosen before it was turned on wait for it
 * to be turned off.
 */
export function McpTokenAccess({ session, settings, onSettings, onError }: {
  session: Session; settings: McpTokenSettings; onSettings(settings: McpTokenSettings): void; onError(message: string): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const pagesById = pagesByIdOf(useProductPages()?.pages ?? []);
  const [editing, setEditing] = useState(false);
  const chosen = settings.allPages ? [] : settings.pages.map((page) => page.id);
  // "모든 페이지" shows where it goes at the press, locked until the answer.
  const [reaching, setReaching] = useState(false);
  async function reach(next: Parameters<typeof chooseMcpTokenPages>[2]) {
    try {
      onSettings(await chooseMcpTokenPages(session, settings.id, next));
    } catch (failure) {
      onError(settingsErrorMessage(failure, t("developerTools.mcpToken.pagesFailed")));
      throw failure;
    }
  }
  return (
    <section className={styles.card} data-mcp-token-card="access">
      <div className={own.cardHead}>
        <div>
          <h2 className={styles.cardTitle}>{t("developerTools.mcpToken.access")}</h2>
          <p className={`${styles.description} ${own.description}`}>{t("developerTools.mcpToken.accessDescription")}</p>
        </div>
        <button type="button" className={token.editAccess} data-mcp-token-access-edit onClick={() => setEditing(true)}>
          {t("developerTools.internal.editAccess")}</button>
      </div>
      <div className={token.pagesBox} data-mcp-token-pages={settings.allPages ? "all" : settings.pages.length}>
        <label className={token.allPagesRow} data-mcp-token-all-pages>
          <FileText size="regular" aria-hidden="true" />
          <span className={own.ownerText}>
            <strong>{t("developerTools.mcpToken.allPages")}</strong>
            <small>{settings.allPages && settings.keptPages ? t("developerTools.mcpToken.allPagesKept", { count: settings.keptPages })
              : t("developerTools.mcpToken.allPagesNote")}</small>
          </span>
          <PendingCheckbox look="switch" checked={settings.allPages} busy={reaching}
            onChange={(all) => { setReaching(true); void reach({ allPages: all }).catch(() => undefined).finally(() => setReaching(false)); }} />
        </label>
        {settings.allPages ? null : settings.pages.length ? <>
          <p className={own.note}>{t("developerTools.mcpToken.pagesNote")}</p>
          {settings.pages.map((page) => (
            <div key={page.id} className={own.pageRow} data-mcp-token-page={page.id}>
              <PageIconGlyph page={listedPageIcon(pagesById[page.id], page)} size={18} emojiBox={20} />
              <span>{page.title || untitledPageDisplayTitle(listedPageNameKind(page))}</span>
            </div>
          ))}
        </> : <div className={token.empty}>
          <FileText size="card" aria-hidden="true" />
          <strong>{t("developerTools.mcpToken.noPages")}</strong>
          <span>{t("developerTools.mcpToken.noPagesNote")}</span>
        </div>}
      </div>
      <h3 className={token.managersTitle}>{t("developerTools.mcpToken.managers")}</h3>
      <div className={own.ownerRow}>
        <span className={token.managerMark} aria-hidden="true"><UserIcon size="regular" /></span>
        <span className={own.ownerText}>
          <strong>{t("developerTools.mcpToken.managersOwner")}</strong>
          <small>{t("developerTools.mcpToken.managersOwnerNote")}</small>
        </span>
      </div>
      {editing && settings.workspaces[0] ? <ConnectionPagesAccessDialog session={session} chosen={new Set(chosen)}
        workspaceId={settings.workspaces[0].id} failedText={t("developerTools.mcpToken.pagesFailed")}
        applyAll={(pageIds) => reach({ allPages: false, pageIds })} onChanged={() => undefined} onClose={() => setEditing(false)} /> : null}
    </section>
  );
}
