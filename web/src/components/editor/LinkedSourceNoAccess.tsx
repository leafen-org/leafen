import type { GraphView } from "@/contentGraph";
import { EyeSlashIcon } from "@/icons/leafen";
import type { Session } from "@/types";
import { ViewIcon, viewDisplayName } from "@/components/database/databaseViewShared";
import tabStyles from "@/components/database/DatabaseLinkPending.module.css";
import { blockItemText } from "./blockItemText";
import { NoAccessRequest } from "./NoAccessRequest";
import styles from "./LinkedSourceNoAccess.module.css";

/**
 * A linked view whose source database the reader may not see — on a page
 * they can open, or a published page whose source isn't published with it —
 * in the view's place, as Notion's says it to a reader without the source
 * (seen 2026-12-06 in Chrome at 1440, dpr 1: a member and a guest, each in
 * their own tab at their own time, the view's maker's database linked on a
 * page shared with them): the view's tabs as a view block's, the chosen one
 * a chip, then 8 under them a box 32 in holding a crossed-out eye, "no
 * access" (17px, 600) and a line under it naming the database the view
 * shows, never the database's own name, at most 300 wide, and for someone
 * signed in "사용 권한 요청", which asks for the page holding the source
 * (NoAccessRequest); a published page's visitor has no one to ask as and
 * no button. Its rows and name stay withheld by the read that left the
 * source out.
 */
export function LinkedSourceNoAccess({ view, views, session, sourceAddress, onSelect }: {
  /** The chosen view, the block's own; none when the read left the views out too. */
  view?: GraphView;
  views: readonly GraphView[];
  /** Who reads: none on a published page's visitor screen. */
  session: Session | null;
  /** The source database's address, which a request names: its block's ID. */
  sourceAddress: string;
  onSelect?(view: GraphView): void;
}) {
  return (
    <div contentEditable={false} data-inline-database-missing="" data-linked-source-no-access="">
      {view ? (
        <div className={tabStyles.tabs} data-linked-source-no-access-tabs="">
          {views.map((candidate) => candidate.id === view.id
            ? <span key={candidate.id} className={tabStyles.tab}><ViewIcon view={candidate} size="regular" />{viewDisplayName(candidate)}</span>
            : <button key={candidate.id} type="button" className={tabStyles.tab} data-chosen="false" onClick={() => onSelect?.(candidate)}>
              <ViewIcon view={candidate} size="regular" />{viewDisplayName(candidate)}
            </button>)}
        </div>
      ) : null}
      <div className={styles.box}>
        <EyeSlashIcon size="wide" weight="regular" className={styles.icon} aria-hidden="true" />
        <div className={styles.words}>
          <div className={styles.title}>{blockItemText("database.noAccess")}</div>
          <div className={styles.body}>{blockItemText("database.noAccessBody")}</div>
        </div>
        {session && sourceAddress ? <NoAccessRequest session={session} address={sourceAddress} mark="linked-source" /> : null}
      </div>
    </div>
  );
}
