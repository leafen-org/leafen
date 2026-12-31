import { type ComponentProps, Suspense } from "react";
import { useTranslation } from "react-i18next";
import { AppSelect } from "@/components/AppSelect";
import { type AgentReach, REACHES_ALL } from "@/lib/agentReach";
import { lazyScreen } from "@/lib/lazyScreen";
import type { Session } from "@/types";
import css from "./AgentReach.module.css";

// The page list and its window come once pages are to be chosen: the start screen, which
// this window opens on too, draws no page.
const LazyReachPages = lazyScreen(() => import("./AgentReachPages").then((module) => ({ default: module.AgentReachPages })));

/** Waits by itself: a wait that hid the window around it laid that window over the page window as it came back. */
export function AgentReachPages(props: ComponentProps<typeof LazyReachPages>) {
  return <Suspense fallback={null}><LazyReachPages {...props} /></Suspense>;
}

/**
 * "이 에이전트가 볼 곳": everything its person reaches, or only the pages they
 * choose — chosen before the connection is made, so it is held to them from
 * its first moment, not once its page is found and changed. The window that
 * connects an agent, the question before another computer's agent is let in
 * and the forms of a key made by hand (`forKey`) all choose by it.
 */
export function AgentReachChoice({ session, workspaceId, guest = false, forKey = false, asked = false, inRows = false, reach, onChange, picking, onPicking }: {
  session: Session;
  /** The workspace the pages come from first, the only one with `forKey`: a key made by hand is one workspace's. */
  workspaceId: string;
  /** A guest's agent reaches the pages shared with them, no more. */
  guest?: boolean;
  forKey?: boolean;
  /** In a question, which says what the choice means itself. */
  asked?: boolean;
  /** Between a settings group's rows, spaced as they are. */
  inRows?: boolean;
  reach: AgentReach;
  onChange(reach: AgentReach): void;
  /** Whether the window that chooses the pages is open: opened by the choice, and by a press that needs them chosen. */
  picking: boolean;
  onPicking(picking: boolean): void;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const title = t(forKey ? "agents.reach.keyTitle" : "agents.reach.title");
  const note = reach.chosen ? t(forKey ? "agents.reach.chosenKeyNote" : "agents.reach.chosenNote")
    : t(forKey ? "agents.reach.everyKeyNote" : guest ? "agents.narrowLineGuest" : "agents.reach.everywhereNote");
  return (
    <div className={inRows ? `${css.reach} ${css.inRows}` : css.reach} data-agent-reach={reach.chosen ? reach.pages.length : "all"}>
      <div className={css.head}>
        <div className={css.words}>
          <strong>{title}</strong>
          {asked ? null : <p className={css.note}>{note}</p>}
        </div>
        <AppSelect look="value" plain="ticked" menuWidth={220} menuGap={8} menuAlign="end" aria-label={title}
          value={reach.chosen ? "chosen" : "all"} onChange={(event) => {
            const chosen = event.target.value === "chosen";
            if (chosen === reach.chosen) return;
            onChange(chosen ? { chosen: true, workspaceId, pages: [] } : REACHES_ALL);
            onPicking(chosen);
          }}>
          <option value="all">{t(forKey ? "agents.reach.everyPage" : "agents.reach.everywhere")}</option>
          <option value="chosen">{t("agents.reach.chosen")}</option>
        </AppSelect>
      </div>
      {reach.chosen ? <AgentReachPages session={session} reach={reach} oneWorkspace={forKey} onChange={onChange}
        picking={picking} onPicking={onPicking} /> : null}
    </div>
  );
}
