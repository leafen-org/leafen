import { useTranslation } from "react-i18next";
import { listed } from "@/lib/sentenceGap";
import { movedAddress, workspaceStandingOf } from "@/lib/movedWorkspace";
import { openMovedServer } from "@/lib/profileSwitch";
import type { Workspace } from "@/types";
import styles from "../admin/BackupFailureNotice.module.css";

/** The servers the account's workspaces here moved to, each with their names; none while one of them still takes changes here. */
export function movedAway(workspaces: readonly Workspace[]): { address: string; names: string[] }[] {
  const places = new Map<string, string[]>();
  for (const workspace of workspaces) {
    const address = movedAddress(workspaceStandingOf(workspace));
    if (!address) return [];
    places.set(address, [...(places.get(address) ?? []), workspace.name]);
  }
  return [...places].map(([address, names]) => ({ address, names }));
}

/**
 * Over the start screen of a server whose workspaces have all moved to
 * another one: where they are now, with it to open. The band over the
 * workspace itself says so only once the pages are opened from here
 * (product/ServerMovedNotice.tsx).
 */
export function MovedWorkspacesBand({ moved }: { moved: { address: string; names: string[] }[] }) {
  const { t } = useTranslation("app");
  return moved.map(({ address, names }) => {
    const text = t("serverMoved.startScreen", { workspaces: listed(names), address });
    return (
      <div key={address} className={styles.notice} role="status" data-workspaces-moved-away>
        <span className={styles.text} title={text}>{text}</span>
        <a className={styles.action} href={address} rel="noreferrer"
          onClick={(event) => { event.preventDefault(); openMovedServer(address); }}>{t("serverMoved.open")}</a>
      </div>
    );
  });
}
