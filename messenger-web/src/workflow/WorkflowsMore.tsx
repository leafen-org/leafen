// The workflows page's ⋮, beside "+ 새 항목", as Slack's: "워크플로 통합
// 관리" with its 관리자 mark, for administrators, opening the admin pages'
// workflow permissions in a tab of their own; then "고객지원센터" and
// "피드백 보내기", which lead to Leafen's own guide and its GitHub issues
// where Slack's lead to its help center — never another product's.
import { useContext, useState } from "react";

import { adminPath } from "../address";
import * as I from "../icons";
import { Under } from "../Under";
import { PeopleContext } from "../usePeople";
import type { Words } from "../words";

/** Leafen's guide, its first page. */
const GUIDE = "https://github.com/leafen-org/leafen/blob/main/docs/guide/README.md";
/** Where Leafen's people tell it what they think: a new issue, a bug or an idea. */
const FEEDBACK = "https://github.com/leafen-org/leafen/issues/new/choose";

const outside = (address: string) => void window.open(address, "_blank", "noopener,noreferrer");

export function WorkflowsMore({ t, me, team }: { t: Words; me: string; team: string }) {
  const [open, setOpen] = useState(false);
  const admin = Boolean(useContext(PeopleContext).users[me]?.is_admin);
  const go = (address: string) => () => (setOpen(false), outside(address));
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={18} /></button>
      {open && (
        <Under label={t("moreActions")} onClose={() => setOpen(false)}>
          <div role="menu" className="m-wf-more">
            {admin && team && (
              <>
                <button type="button" role="menuitem" onClick={() => (setOpen(false), window.open(`${adminPath(team, "rules")}#workflows`, "_blank", "noopener"))}>
                  <span>{t("wfManageIntegrations")}</span><span className="m-wf-more-mark">{t("wfAdminMark")}</span><I.OpenInNew size={16} />
                </button>
                <div className="m-menu-line" role="separator" />
              </>
            )}
            <button type="button" role="menuitem" onClick={go(GUIDE)}><span>{t("wfHelpCenter")}</span><I.OpenInNew size={16} /></button>
            <button type="button" role="menuitem" onClick={go(FEEDBACK)}><span>{t("wfSendFeedback")}</span><I.OpenInNew size={16} /></button>
          </div>
        </Under>
      )}
    </span>
  );
}
