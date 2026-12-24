// A conversation as it is open — its header and tabs, what its tab shows
// (its messages, pins, files, a canvas…) and the box to write in —, the
// same wherever it stands: in the frame's middle, or in the split view
// beside it (narrow: its header's bell and search in its ⋮ there).
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useContext, useMemo } from "react";

import { acts, useChannelRules } from "./channelRules";
import { closeConversation } from "./channelDrawn";
import { useSettingUp } from "./channelTemplates/setting";
import { SettingUp, TemplatesHere } from "./channelTemplates/SettingUp";
import { CodeChannelBar, useCodeChannel } from "./CodeChannel";
import { Composer } from "./Composer";
import { MESSAGE_ROWS } from "./messageRows";
import { CodeHeader } from "./CodeHeader";
import { useCodeState } from "./codeStates";
import { ConversationHeader, membersLabel } from "./ConversationHeader";
import { FilesPane } from "./FilesPane";
import { TopPane } from "./FileTabPane";
import { conversationName, type Conversation, type FrameProps } from "./Frame";
import * as I from "./icons";
import { JoinCard } from "./JoinCard";
import { cameSince, JoinedCard } from "./JoinedCard";
import { TemporaryBar } from "./JoinFor";
import { AgentIntro } from "./kit/AgentIntro";
import { AppAbout, AppHome, AppTabs, type useAppPlace } from "./kit/AppHome";
import { TalkHistory, useTalk } from "./kit/Talk";
import { MessageList } from "./MessageList";
import { PausedBanner } from "./PausedBanner";
import { PinnedPane } from "./PinnedPane";
import { ScreenBoundary } from "./ScreenBoundary";
import { movePlaces } from "./SectionDialogs";
import { conversationInWords } from "./SectionNotice";
import { sendFiles } from "./sendFiles";
import { ShareLinkBand } from "./ShareLink";
import { menuOpeners, rowOf, useRowMenu } from "./SidebarMenu";
import { ThreadPane } from "./ThreadPane";
import { isGiven } from "./useGivenFiles";
import { PeopleContext } from "./usePeople";
import { AgentViewPane } from "./AgentViews";
import { Welcome } from "./Welcome";
import { AT, ChannelWords, useChannelLocked } from "./channelMark";
import { ChannelWorkflows } from "./workflow/ChannelWorkflows";
import { FeaturedBox } from "./workflow/FeaturedBox";

export function ConversationView(props: FrameProps & { current: Conversation; app: ReturnType<typeof useAppPlace>; narrow?: boolean }) {
  const { t, language, me, current, names, actions, thread, onSend, app, messages } = props;
  const people = useContext(PeopleContext);
  // The open channel's apps (their bots), counted apart from its people.
  const appsHere = (props.memberIDs ?? []).filter((id) => people.users[id]?.is_bot);
  const channelName = conversationName(current);
  const locked = useChannelLocked(current.kind === "channel" ? current.id : "");
  // Its name as words say it.
  const said = current.kind === "channel" && !locked ? `#${channelName}` : channelName;
  const titleMenu = useRowMenu(props);
  const title = rowOf(props);
  const split = props.split;
  // An app one talks with: its conversation stands in the messages' place.
  const talking = Boolean(app.info?.assistant) && app.tab === "messages";
  const talk = useTalk(app.info, talking, current.id, thread?.parent.ts, actions.onThread);
  // Whom a message may name: the people, and the apps' bots.
  const mentionable = useMemo(
    () => [
      ...props.people.filter((one) => !one.bot),
      ...Object.values(people.users)
        .filter((one) => one.profile?.api_app_id)
        .map((one) => ({ id: one.id, name: one.profile?.display_name || one.real_name || one.id, bot: true })),
    ],
    [props.people, people.users],
  );
  // With one whose account is deactivated: what was said is read, nothing is written.
  const left = current.kind === "dm" && Boolean(people.users[current.person.id]?.deleted);
  const outside = current.kind === "channel" && current.member === false, mayChange = !outside && !left && !(current.kind === "channel" && current.archived);
  const rules = useChannelRules(current.kind === "channel" ? current.id : undefined);
  // Their way in and what they may do there: one kept from posting begins nothing there.
  const posts = !outside && rules.mayPost;
  const starred = current.kind === "channel"
    ? Boolean(props.channels.find((one) => one.id === current.id)?.starred)
    : current.kind === "dm"
      ? Boolean(props.talks.find((one) => one.id === current.person.id)?.starred)
      : Boolean(props.groups.find((one) => one.id === current.id)?.starred);
  const move = props.sections && movePlaces(t, props.sections, current.id,
    conversationInWords(channelName, current.kind === "channel" ? "channel" : undefined, Boolean(props.channels.find((one) => one.id === current.id)?.isPrivate)));
  // An agent's code channel: its header's own, its bar and commands.
  const coded = useCodeState(current.id) && current.id;
  const code = useCodeChannel(coded);
  // Just come into, it says so at its end (JoinedCard.tsx) — but a code channel, where the agent's work is what there is.
  const came = current.kind === "channel" && !coded && mayChange ? cameSince(messages, me?.id ?? "", props.openedAt) : "";
  // Shared with another organization: marked.
  const sharedHere = current.kind === "channel" && props.channels.some((one) => one.id === current.id && one.shared);
  // Joined for a while: when it ends (the bar above the box, no star).
  const temporaryUntil = (current.kind === "channel" && props.channels.find((one) => one.id === current.id)?.temporary) || 0;
  // A bundle of canvases, lists and workflows being made in it: shown in its messages' place.
  const setting = useSettingUp(current.id);
  const head = {
    names, t, current, starred, move, view: props.view, pins: props.pinned.length, onView: props.onView, onDetails: props.onDetails,
    onClose: split ? split.onClose : props.onCloseView, narrow: props.narrow, membersLabel: membersLabel(t, current, props.memberIDs ?? [], me, names, appsHere), apps: appsHere.length,
    mayPost: rules.mayPost, mayFlow: acts(rules, "can_manage_workflows"), onStar: props.onStar, onCopy: props.onCopy, onLeave: props.onLeave, notify: props.notify,
    onTitleMenu: title ? menuOpeners(titleMenu.onMenu, title).onContextMenu : undefined,
  };
  // Edited in this box; a reply is in its thread's.
  const edited = props.editingScheduled?.thread ? undefined : props.editingScheduled;
  return (
    <>
      {props.editingScheduled ? (
        <>
          <div className="m-header" data-view-head="">
            <span className="m-title">{t("newMessage")}</span>
            <span className="m-saved-when">{t("savedWhen", { when: props.editingScheduled.saved })}</span>
          </div>
          <div className="m-to" data-view-head="">
            <span className="m-to-label">{t("to")}</span>
            <strong className="m-to-place">{current.kind === "channel" ? <ChannelWords said={`# ${AT}`} name={channelName} locked={locked} size={15} /> : channelName}</strong>
          </div>
        </>
      ) : (
        coded && current.kind === "channel" ? <CodeHeader {...head} current={current} info={code} /> : (
          <ConversationHeader
            {...head}
            language={language}
            shared={sharedHere}
            onNameGroup={props.onNameGroup}
            temporary={temporaryUntil > 0}
          />
        )
      )}
      {app.info && <AppTabs t={t} info={app.info} tab={app.tab} onTab={app.setTab} />}
      {app.info && app.tab === "home" ? (
        <AppHome t={t} info={app.info} />
      ) : app.info && app.tab === "about" ? (
        <AppAbout t={t} info={app.info} />
      ) : app.info && app.tab === "history" ? (
        <TalkHistory t={t} language={language} app={app.info} onOpen={(ts) => (actions.onThread?.(ts), app.setTab("messages"))} />
      ) : talking ? (
        thread ? <ThreadPane {...props} current={current} talk={{ onNew: () => void talk.begin() }} /> : <p className="m-kit-none m-dim" role="status">{t("kitLoading")}</p>
      ) : isGiven(props.view) ? (
        props.given?.(props.view)
      ) : props.view.startsWith("agent:") ? (
        <AgentViewPane t={t} channel={current.id} view={props.view.slice("agent:".length)} />
      ) : props.view.startsWith("folder:") || props.view.startsWith("file:") ? (
        <TopPane {...{ t, language, names }} me={me?.id ?? ""} channel={current.id} where={said} view={props.view} changes={mayChange} onGone={() => props.onView?.("messages")} />
      ) : props.view === "workflows" ? (
        <ChannelWorkflows t={t} language={language} channel={current.id} changes={mayChange && acts(rules, "can_manage_workflows")} names={names} people={props.people} channels={props.channels} />
      ) : props.view === "files" ? (
        <FilesPane t={t} language={language} channel={current.id} changes={mayChange} where={current.kind === "channel" ? current.name : undefined} names={names} me={me?.id ?? ""} />
      ) : props.view === "pins" ? (
        <PinnedPane t={t} language={language} channel={current.id} pinned={props.pinned} actions={actions} names={names} />
      ) : setting ? (
        <SettingUp t={t} channel={current.id} name={channelName} state={setting} />
      ) : (
      <MessageList
        t={t}
        language={language}
        channelName={channelName}
        codeChannel={Boolean(coded)}
        welcome={
          <Welcome t={t} language={language} current={current} me={me?.id} names={names} app={Boolean(app.info)} posts={posts} />
        }
        after={came && current.kind === "channel" && <JoinedCard key={came} came={came} onSeen={props.onSeen} t={t} current={current} starred={starred} onStar={props.onStar} move={move} notify={props.notify} />}
        messages={messages}
        start={props.start}
        newLine={props.newLine}
        onLineSeen={props.onLineSeen}
        failure={props.readFailure}
        onOlder={props.onOlder}
        actions={actions}
        names={names}
        scrollKey={current.id}
        channel={current.id}
        highlight={thread?.parent.ts}
        jump={props.jump}
        behind={props.behind}
        onNewer={props.onNewer}
        onSeen={outside ? undefined : props.onSeen}
        apart={props.narrow}
      />
      )}
      {talking || app.tab !== "messages" || props.view !== "messages" ? null : app.info && (!app.info.messages || app.info.messages_read_only) ? (
        <div className="m-archived-bar">{t("appTakesNoMessages")}</div>
      ) : current.kind === "channel" && current.archived ? (
        <div className="m-archived-bar">
          {/* Its name set apart: "#name", a private one's name alone. */}
          {sentencePlaces({ unarchive: <button type="button" className="m-marker-link" onClick={props.onUnarchive}>{t("archivedBarLink")}</button> },
            (at) => (current.frozen ? t("frozenBar", { channel: AT }) : t("archivedBar", { channel: AT, ...at })),
            (said) => <ChannelWords said={said} name={channelName} marking={locked ? "none" : "always"} bold />)}
        </div>
      ) : left ? (
        <div className="m-archived-bar m-left-bar">
          <I.Archive size={18} /> <span>{t("deactivatedBar")}</span>
          <button type="button" className="m-outline" onClick={() => void closeConversation(current.id)}>{t("close")}</button>
        </div>
      ) : !outside && !rules.mayPost ? (
        <div className="m-archived-bar m-post-bar">{t(rules.mayThread ? "postBarThreads" : "postBar")}</div>
      ) : outside ? (
        <>
          {coded && <CodeChannelBar t={t} channel={coded} info={code} inside={false} />}
          <JoinCard t={t} name={channelName} outsiders={props.outsiders ?? []} agent={coded && code?.agent_user_id} names={names} onJoin={props.onJoin} />
        </>
      ) : (
        <>
        {temporaryUntil > 0 && <TemporaryBar t={t} language={language} until={temporaryUntil} onKeep={() => props.onKeep?.()} />}
        {current.kind === "dm" && !current.person.me && !current.person.bot && (
          <PausedBanner t={t} user={current.person.id} name={current.person.name} channel={current.id}
            lastMine={props.messages.at(-1)?.user === me?.id ? props.messages.at(-1)?.ts : undefined} />
        )}
        {coded && <CodeChannelBar key={`bar ${coded}`} t={t} channel={coded} info={code} inside />}{current.kind === "channel" && <ShareLinkBand t={t} channel={current.id} />}
        {app.info?.agent && <ScreenBoundary t={t} card><AgentIntro t={t} info={app.info} onAsk={(words) => void onSend?.(words)} /></ScreenBoundary>}
        {/* A conversation that features workflows has their buttons in the box's place (FeaturedBox.tsx). */}
        <FeaturedBox key={current.id} t={t} channel={edited ? "" : current.id} drafted={Boolean(props.drafts?.[`${current.id}|`])}>
          {(pressed) => (
          <Composer
            key={edited ? `scheduled-${edited.id}` : current.id}
            t={t}
            language={language}
            current={current}
            people={mentionable}
            slash={props.slash}
            draft={edited ? edited.blocks : props.drafts?.[`${current.id}|`]?.blocks}
            draftFiles={edited ? edited.files : props.drafts?.[`${current.id}|`]?.files}
            draftsKnown={edited ? true : props.draftsKnown}
            place={edited ? undefined : `${current.id}|`}
            names={names}
            editing={edited?.editing}
            onDraft={edited ? undefined : (text, blocks, files) => props.onDraft?.(current.id, "", text, blocks, files)}
            onSeeScheduled={() => props.onOutbox?.("scheduled")}
            onUp={(edit) => {
              const list = document.querySelectorAll<HTMLElement>(`${props.narrow ? ".m-split-pane" : ".m-view"} .m-messages :is(${edit ? ".m-message[data-mine]" : MESSAGE_ROWS})`);
              const last = list[list.length - 1];
              // An edit begun here comes back to the box as it ends (Message.tsx).
              if (!edit) return last?.focus();
              last?.scrollIntoView({ block: "nearest" });
              last?.dispatchEvent(new KeyboardEvent("keydown", { key: "e", bubbles: true }));
            }}
            onSend={(text, _also, blocks) => onSend?.(text, blocks)}
            onSendFiles={edited ? undefined : (text, blocks, files, shown) => sendFiles(current.id, undefined, text, blocks, files, shown)}
            onUndoSend={edited || people.users[me?.id ?? ""]?.is_restricted ? undefined : props.onUndoSend}
            onSchedule={props.onSchedule && ((said, at) => props.onSchedule!({ channel: current.id }, said, at))}
            opensToWrite={pressed}
            scheduled={props.scheduled?.[`${current.id}|`]}
          />
          )}
        </FeaturedBox>
        </>
      )}
      {titleMenu.menu}
      {current.kind === "channel" && !props.narrow && <TemplatesHere t={t} language={language} channel={current.id} name={channelName} />}
    </>
  );
}
