// What stands over a conversation's first message: a channel's own
// (ChannelWelcome.tsx), whom a direct message is with — one's own space, an
// app, someone —, or a group's people.
import { useContext } from "react";

import { ChannelWelcome } from "./ChannelWelcome";
import { conversationName, type Conversation } from "./Frame";
import { GroupWelcome } from "./GroupName";
import { broadcast } from "./liveBus";
import { PresenceMark } from "./Presence";
import { Avatar } from "./ui";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";
import { noted } from "./namesSaid";

export function Welcome({ t, language, current, me, names, app, posts }: {
  t: Words; language: string; current: Conversation; me?: string; names: Record<string, string>; app: boolean; posts?: boolean;
}) {
  const people = useContext(PeopleContext);
  const name = conversationName(current);
  if (current.kind === "channel")
    return (
      <div className="m-welcome">
        <ChannelWelcome t={t} language={language} id={current.id} name={name} archived={current.archived} me={me} names={names} posts={posts} />
      </div>
    );
  if (current.kind === "group") return <GroupWelcome t={t} language={language} people={current.people} />;
  const { person } = current;
  const left = Boolean(people.users[person.id]?.deleted) && !person.bot;
  return (
    <div className="m-welcome m-dm-welcome">
      <Avatar name={name} size={72} id={person.id} />
      <h2>{left ? noted(name, t("kindDeactivated")) : name}{person.me && noted("", t("you"))} {left ? null : person.bot ? <span className="m-bot-word">
        {t(app || people.users[person.id]?.is_workflow_bot === false ? "appWord" : "wfWorkflowWord")}</span> : <PresenceMark t={t} id={person.id} size={18} />}</h2>
      {person.me ? (
        <>
          <p><strong>{t("ownSpace")}</strong> {t("ownSpaceIntro")}</p>
          <span className="m-dm-own">
            <button type="button" className="m-outline" onClick={() => broadcast({ type: "edit_profile" })}>{t("ownSpaceEdit")}</button>
            <button type="button" className="m-outline" onClick={() => broadcast({ type: "choose_photo" })}>{t("ownSpacePhoto")}</button>
          </span>
        </>
      ) : (
        <>
          <p>{t(person.bot ? "appDmIntro" : "dmIntro", { name: person.bot ? name : `@${name}` })}</p>
          {!person.bot && <button type="button" className="m-outline" onClick={() => people.open?.(person.id)}>{t("viewProfile")}</button>}
        </>
      )}
    </div>
  );
}
