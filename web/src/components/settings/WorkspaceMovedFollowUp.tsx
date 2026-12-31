import { useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { pageHref } from "@/lib/navigation";
import { settingsErrorMessage, writeUncertainMark } from "@/lib/settingsErrors";
import { LinePieces } from "@/components/LinePieces";
import { useProductPages } from "@/components/product/productPagesContext";
import type { Session } from "@/types";
import type { WorkspaceMovedSummary } from "@/workspaceMoveApi";
import { styles } from "./workspaceSettingsOverviewStyles";
import move from "./WorkspaceMoveSetting.module.css";
import { memberCandidatesAt } from "./useAddMembersNames";

/**
 * What a move here left to do: invite the people who weren't matched with an
 * account here, and turn public again what was public there, its forms too.
 */
export function WorkspaceMovedFollowUp({ session, workspaceId, moved }: { session: Session; workspaceId: string; moved: WorkspaceMovedSummary }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const [invited, setInvited] = useState<Record<string, "busy" | "done" | "failed">>({});
  // Why the last invitation wasn't made, said under the people.
  const [failure, setFailure] = useState("");
  const invite = async (email: string) => {
    setFailure("");
    setInvited((current) => ({ ...current, [email]: "busy" }));
    try {
      const person = (await memberCandidatesAt(session, workspaceId, [email.toLowerCase()])).get(email.toLowerCase());
      if (person) await api.grantWorkspaceMember(session, workspaceId, person.userId);
      else await api.addWorkspaceMemberByEmail(session, workspaceId, { email, role: "member" });
      setInvited((current) => ({ ...current, [email]: "done" }));
    } catch (error) {
      setInvited((current) => ({ ...current, [email]: "failed" }));
      setFailure(settingsErrorMessage(error, t("memberAddFailed")));
    }
  };
  const pages = [...moved.links, ...moved.sites.filter((site) => !moved.links.some((link) => link.pageId === site.pageId))];
  // An untitled page as the page list names it — a full-page database by its kind — else a page's name.
  const listed = useProductPages()?.pages;
  const untitled = (pageId: string) => untitledPageDisplayTitle(listed?.find(({ id }) => id === pageId) ?? "page");
  return (
    <div className={`${styles.securityRow} ${move.row}`} data-workspace-moved-follow-up>
      <div className={styles.securityInstruction}>
        {moved.people.length ? <>
          <strong>{t("move.movedPeopleTitle", { count: moved.people.length })}</strong>
          <span>{t("move.movedPeopleHelp")}</span>
          {moved.people.map((person) => (
            <div key={person.email} className={move.pair} data-workspace-moved-person>
              {/* Someone the old server had only invited is named by their address. */}
              <span><LinePieces pieces={[...new Set([person.name, person.email])]} /></span>
              <button type="button" className={styles.secondaryButton} disabled={invited[person.email] === "busy" || invited[person.email] === "done"}
                onClick={() => void invite(person.email)}>
                {invited[person.email] === "done" ? t("move.movedInvited") : invited[person.email] === "failed" ? t("move.movedInviteAgain") : t("move.movedInvite")}
              </button>
            </div>
          ))}
          {failure ? <div className={move.error} role="alert" {...writeUncertainMark(failure)}>{failure}</div> : null}
        </> : null}
        {pages.length ? <>
          <strong>{t("move.movedPublicTitle", { count: pages.length })}</strong>
          <span>{t("move.movedPublicHelp")}</span>
          {pages.map((page) => (
            <a key={page.pageId} className={move.pair} href={pageHref(page.pageId)} data-workspace-moved-public>
              {page.title || untitled(page.pageId)}
            </a>
          ))}
        </> : null}
        {moved.forms.length ? <>
          <strong>{t("move.movedFormsTitle", { count: moved.forms.length })}</strong>
          <span>{t("move.movedFormsHelp")}</span>
          {moved.forms.map((form) => (
            <a key={form.viewId} className={move.pair} href={pageHref(form.pageId, new URLSearchParams({ v: form.viewId }))} data-workspace-moved-form>
              {form.title || t("publicUntitled")}
            </a>
          ))}
        </> : null}
      </div>
    </div>
  );
}
