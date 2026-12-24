// The sidebar's own rows over its sections: 읽지 않은 항목 (when the reader
// shows it), 스레드, 허들, 초안 및 전송됨, 저장됨, 디렉터리, 에이전트 세션 (once
// there is any) — each hidden as 환경설정 › 홈 says, each an item at the top of
// the sidebar's tree.
import type { FrameProps } from "./Frame";
import { useAgentThreads } from "./codeStates";
import { HuddleFaces } from "./huddle/HuddleBits";
import * as I from "./icons";
import { useScheduledComments } from "./scheduledComments";
import { broadcast } from "./liveBus";
import { inOrder } from "./MenuParts";
import { LEADS } from "./menuOrder";
import { useMyPref } from "./myPrefs";
import { useSavedFileCount } from "./SavedFiles";

const LEAD = { type: "button", role: "treeitem", "aria-level": 1, tabIndex: -1, "data-leads": true } as const;

export function SidebarLeads(props: FrameProps & { bulk: boolean }) {
  const scheduled = (props.outboxCounts?.scheduled ?? 0) + useScheduledComments().length;
  const { t } = props;
  const hidden = new Set(useMyPref("sidebar_hide").split(",").filter(Boolean));
  // 저장됨 is there while a message or a file is saved; how many, its page says.
  const saved = props.savedCount + useSavedFileCount();
  // The Unreads row is off until the reader shows it (Preferences › Home), and
  // there, picked, while its page is open (⇧⌘A opens it either way).
  const showUnreads = useMyPref("sidebar_unreads") === "true" || props.pageRow === "unreads";
  // Agents' sessions, once agents work somewhere of the reader's: in a code channel they are in, or a thread.
  const looked = props.current?.kind === "channel" && props.current.member === false ? props.current.id : "";
  const works = useAgentThreads() || props.channels.some((one) => one.agent && one.id !== looked);
  const sessions = (works && !hidden.has("sessions")) || props.pageRow === "sessions";
  return (
    <div className={props.bulk ? "m-bulk-off" : "m-sidebar-rows"} inert={props.bulk}>
      {inOrder(LEADS, {
        unreads: showUnreads && (
          <button {...LEAD} className="m-row" aria-current={props.pageRow === "unreads"} onClick={props.onUnreads}>
            <span className="m-row-icon"><I.Unreads size={16} /></span>
            <span className="m-row-name">{t("unreads")}</span>
          </button>
        ),
        threads: (!hidden.has("threads") || props.threadsWait) && (
          <button {...LEAD} className={`m-row${props.threadsWait ? " m-unread" : ""}`} aria-current={props.pageRow === "threads"} onClick={props.onThreads}>
            <span className="m-row-icon"><I.Thread size={16} /></span>
            <span className="m-row-name">{t("threads")}</span>
          </button>
        ),
        saved: saved > 0 && !hidden.has("saved") && (
          <button {...LEAD} className="m-row" aria-current={props.pageRow === "saved"} onClick={props.onSaved}>
            <span className="m-row-icon"><I.Bookmark size={16} /></span>
            <span className="m-row-name">{t("saved")}</span>
          </button>
        ),
        drafts: !hidden.has("drafts") && (
          <button {...LEAD} className="m-row" aria-current={props.pageRow === "outbox"} onClick={() => props.onOutbox?.()}>
            <span className="m-row-icon"><I.Send size={16} /></span>
            <span className="m-row-name">{t("draftsSent")}</span>
            {(props.outboxCounts?.drafts ?? 0) > 0 && (
              <span className="m-row-mark"><I.Compose size={12} />{props.outboxCounts?.drafts}</span>
            )}
            {scheduled > 0 && <span className="m-row-mark"><I.Clock size={12} />{scheduled}</span>}
          </button>
        ),
        huddles: !hidden.has("huddles") && (
          <button {...LEAD} className="m-row" aria-current={props.pageRow === "huddles"} onClick={props.onHuddles}>
            <span className="m-row-icon"><I.Headphones size={16} /></span>
            <span className="m-row-name">{t("huddles")}</span>
            <HuddleFaces names={props.names} />
          </button>
        ),
        directory: !hidden.has("directory") && (
          <button {...LEAD} className="m-row" aria-current={props.pageRow === "directory"} onClick={() => props.onDirectory?.("people")}>
            <span className="m-row-icon"><I.Directory size={16} /></span>
            <span className="m-row-name">{t("directories")}</span>
          </button>
        ),
        sessions: sessions && (
          <button {...LEAD} className="m-row" aria-current={props.pageRow === "sessions"} onClick={() => broadcast({ type: "open_sessions" })}>
            <span className="m-row-icon"><I.Apps size={16} /></span>
            <span className="m-row-name">{t("agentSessions")}</span>
          </button>
        ),
      })}
      <div className="m-sidebar-divider" />
    </div>
  );
}
