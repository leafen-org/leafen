import type { ReactNode } from "react";
import { ownWords } from "@/lib/textDirection";
import styles from "./SearchScope.module.css";

/**
 * A row's place on its gray line, led by its workspace's name where it is
 * another workspace than the one open ("베타 랩 · 위 페이지"), as the search
 * of every workspace names them (searchScope.ts); the name alone for a page
 * at that workspace's top. The open workspace's rows show their place alone.
 */
export function SearchWorkspacePlace({ workspace, className, children }: {
  workspace: string | undefined;
  className?: string;
  /** The place, none for a page at the top. */
  children: ReactNode;
}) {
  if (!workspace) return <>{children}</>;
  return (
    <span className={className ? `${styles.workspacePlace} ${className}` : styles.workspacePlace} data-search-workspace>
      <span className={styles.workspaceName} {...ownWords()}>{workspace}</span>
      {children ? <><span className={styles.workspaceDot} aria-hidden="true">·</span>{children}</> : null}
    </span>
  );
}
