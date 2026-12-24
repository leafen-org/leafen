import { useTranslation } from "react-i18next";

import { api } from "../../api";
import type { NativeNotionImportRoot } from "../../notionImportWire.generated";
import type { Session } from "../../types";
import { untitledPageDisplayTitle } from "../../lib/pageTitle";
import styles from "./ImportDialog.module.css";
import toolWindow from "./ToolImportWindow.module.css";

/** What is at the top of the workspace the bundle went into, every window of it. */
export async function readBundleRoots(session: Session, workspaceId: string, connectionId: string, signal: AbortSignal) {
  const roots = new Map<string, NativeNotionImportRoot>();
  for (let cursor = ""; ;) {
    const scope = await api.notionImportScope(session, workspaceId, connectionId, cursor, { signal });
    for (const root of scope.items) roots.set(root.id, root);
    if (!scope.hasMore || !scope.nextCursor || scope.nextCursor === cursor) return [...roots.values()];
    cursor = scope.nextCursor;
  }
}

const rootKey = (id: string) => id.replaceAll("-", "").toLowerCase();

/** Those of a bundle's top pages and databases an earlier move of it didn't take. */
export function bundleRootsNotMoved(roots: readonly NativeNotionImportRoot[], moved: readonly NativeNotionImportRoot[]) {
  const taken = new Set(moved.map((root) => rootKey(root.id)));
  return roots.filter((root) => !taken.has(rootKey(root.id)));
}

/**
 * A bundle's top pages and databases to choose from, as from Notion: those in
 * `leftOut` stay, the rest move. `optional` lets the person go on with none
 * chosen, a move run again having what it took before.
 */
export function ToolBundleRoots({ roots, legend, leftOut, optional = false, onLeftOut, onNext }: {
  roots: readonly NativeNotionImportRoot[];
  legend: string;
  leftOut: ReadonlySet<string>;
  optional?: boolean;
  onLeftOut(next: ReadonlySet<string>): void;
  onNext(chosen: NativeNotionImportRoot[]): void;
}) {
  const { t } = useTranslation(["importDialog", "common"]);
  const moving = roots.filter((root) => !leftOut.has(root.id));
  return (
    <>
      <fieldset className={styles.scopeList} data-tool-roots>
        <legend>{legend}</legend>
        {roots.length > 2 ? (
          <label className={styles.scopeOption} data-tool-roots-all>
            <input type="checkbox" checked={leftOut.size === 0}
              ref={(box) => { if (box) box.indeterminate = leftOut.size > 0 && moving.length > 0; }}
              onChange={() => onLeftOut(leftOut.size ? new Set() : new Set(roots.map((root) => root.id)))} />
            <span><strong>{t("importDialog:tools.allRoots")}</strong></span>
          </label>
        ) : null}
        {roots.map((root) => (
          <label key={root.id} className={styles.scopeOption}>
            <input type="checkbox" name="tool-root" aria-label={root.title || untitledPageDisplayTitle(root.kind)} checked={!leftOut.has(root.id)}
              onChange={(event) => {
                const next = new Set(leftOut);
                if (event.target.checked) next.delete(root.id); else next.add(root.id);
                onLeftOut(next);
              }} />
            <span>
              <strong>{root.title || untitledPageDisplayTitle(root.kind)}</strong>
              <small>{t(root.kind === "database" ? "importDialog:rootKindDataSource" : "importDialog:rootKindPage")}</small>
            </span>
          </label>
        ))}
      </fieldset>
      <footer className={toolWindow.foot}>
        <button type="button" className={styles.primary} disabled={!optional && moving.length === 0} data-tool-roots-next onClick={() => onNext(moving)}>
          {t("importDialog:wizard.next")}
        </button>
      </footer>
    </>
  );
}
