// 환경설정 › 비공개 및 가시성: whether people of connected organizations find
// one by email — with a word that it is this workspace's alone (a preference is
// kept by the server one is signed in to; one's other workspaces are found from
// the workspace switcher's "add" window) —, who may share one's contact with
// people of other organizations, and the people one hides — their messages not
// shown, their mentions and direct messages heard of nowhere — each shown again
// with one press.
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { useContext, useEffect, useState } from "react";
import { callMethod } from "./api";
import { BlockedInvites } from "./BlockedInvites";
import { GuideLink } from "./guide";
import { setHidden, useHiddenPeople } from "./hidePeople";
import * as I from "./icons";
import { setMyPref, useMyPref } from "./myPrefs";
import { Avatar } from "./ui";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";

export function PrivacyPreferences({ t, me, onFind }: { t: Words; me: string; onFind: () => void }) {
  const hidden = useHiddenPeople();
  const found = useMyPref("connect_discoverable") !== "nobody";
  const sharing = useMyPref("contact_sharing");
  // The workspace's name, as its words say it.
  const [workspace, setWorkspace] = useState("");
  // quiet: the workspace's name in the hint, once read.
  useEffect(() => void callMethod("team.info").then((answer) => answer.ok && setWorkspace(String(answer.team?.name ?? ""))), []);
  const users = useContext(PeopleContext).users;
  // One's own address, read from the account where the profile doesn't show it.
  const email = users[me]?.profile?.email || loadSession()?.user.email || "";
  const nameOf = (id: string) => users[id]?.profile?.display_name || users[id]?.real_name || users[id]?.name || id;
  return (
    <section>
      <h3>{t("connectFindable")}</h3>
      <p>{t("connectFindableHint")} <GuideLink to="channels-with-other-organizations">{t("learnMore")}</GuideLink></p>
      <label className="m-preferences-choice">
        <input type="radio" name="connect_discoverable" checked={found} onChange={() => void setMyPref("connect_discoverable", "")} />
        {/* One with no address of their own (a server's first administrator, named alone) has none to show. */}
        <span>{email ? t("connectFindableAnyone", { email }) : t("connectFindableAnyoneNoEmail")}</span>
      </label>
      <label className="m-preferences-choice">
        <input type="radio" name="connect_discoverable" checked={!found} onChange={() => void setMyPref("connect_discoverable", "nobody")} />
        <span>{t("connectFindableNobody")}</span>
      </label>
      <div className="m-pref-alert" role="note">
        <I.Info size={20} />
        <p>
          <strong>{t("prefsThisWorkspaceOnly")}</strong>
          {t("prefsThisWorkspaceOnlyHint")}
          {/* The way to one's other workspaces: the switcher's "add" window. */}
          {" "}<button type="button" className="m-pref-alert-link" onClick={onFind}>{t("findMyWorkspaces")}</button>
        </p>
      </div>
      <hr className="m-preferences-line" />
      <h3>{t("contactSharing")}</h3>
      <p>{t("contactSharingHint", { workspace })} <GuideLink to="channels-with-other-organizations">{t("learnMore")}</GuideLink></p>
      {([["", "contactSharingAll"], ["org", "contactSharingOrg"], ["nobody", "contactSharingNobody"]] as const).map(([value, word]) => (
        <label key={value} className="m-preferences-choice">
          <input type="radio" name="contact_sharing" checked={sharing === value} onChange={() => void setMyPref("contact_sharing", value)} />
          <span>
            {t(word, { workspace })}
            {value === "" && <><br /><span className="m-dim">{t("contactSharingAllHint", { workspace })}</span></>}
          </span>
        </label>
      ))}
      <hr className="m-preferences-line" />
      <BlockedInvites t={t} />
      <hr className="m-preferences-line" />
      <h3>{t("hiddenPeople")}</h3>
      <p>{t("hiddenPeopleHint")} <GuideLink to="hiding-people">{t("learnMore")}</GuideLink></p>
      {hidden.length === 0 ? (
        <div className="m-pref-empty"><I.Info size={16} /><span>{t("hiddenPeopleNone")}</span></div>
      ) : (
        hidden.map((id) => (
          <div key={id} className="m-vip-row">
            <Avatar name={nameOf(id)} size={36} id={id} />
            <strong>{nameOf(id)}</strong>
            <span className="m-vip-end">
              <button type="button" className="m-plain m-small" onClick={() => void setHidden(id, false)}>{t("unhidePerson")}</button>
            </span>
          </div>
        ))
      )}
    </section>
  );
}
