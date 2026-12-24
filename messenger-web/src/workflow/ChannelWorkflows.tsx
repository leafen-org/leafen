// A channel's Workflows tab: its featured workflows — the buttons of its
// message box (FeaturedBox.tsx), up to 15 — and those bookmarked here, each
// under its heading with where to add another ("워크플로 추천", "워크플로 추가"
// — ChannelWorkflowAdd.tsx), or, while a list is empty, a card saying what it
// is for — both cards with neither yet. Under them the templates, a new one and
// the guide.
import { useState } from "react";

import { ReadFailed } from "../FailedLine";
import { GuideLink } from "../guide";
import { useFrontline, useGuest } from "../guest";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { useRead } from "../useRead";
import type { Word, Words } from "../words";
import { ChannelWorkflowAdd } from "./ChannelWorkflowAdd";
import { ChannelWorkflowLine } from "./ChannelWorkflowLine";
import { useChannelList, type ChannelList } from "./channelLists";
import type { Workflow } from "./model";
import { readWorkflows } from "./WorkflowsTab";

import "./channelLists.css";

/** How many workflows a channel has in its lists, its tab shown while any. */
export function useChannelWorkflowCount(channel: string): number {
  return useChannelList("featured", channel).items.length + useChannelList("bookmarked", channel).items.length;
}

// Each list's heading, what it is for and the words of its "add" beside it; and its card's while it is empty:
// its sign, its words and its button's (English says the two "add"s apart).
const LISTS: Record<ChannelList, { head: Word; about: Word; add: Word; offer: Word; button: Word; Mark: typeof I.Star }> = {
  featured: { head: "wfFeaturedHead", about: "wfOfferAbout", add: "wfFeatureTitle", offer: "wfOffer", button: "wfOfferAdd", Mark: I.Star },
  bookmarked: { head: "wfBookmarkedHead", about: "wfBookmarkAbout", add: "wfAddTitle", offer: "wfBookmarkOffer", button: "wfAddButton", Mark: I.Bookmark },
};

/** What a list is for, while it is empty, with where to add one. */
function Offer({ t, list, onAdd }: { t: Words; list: ChannelList; onAdd: () => void }) {
  const { offer, about, button, Mark } = LISTS[list];
  return (
    <div className="m-wf-offer">
      <span className="m-wf-offer-mark" aria-hidden="true"><Mark size={18} /></span>
      <span><strong>{t(offer)}</strong><small>{t(about)}</small></span>
      <button type="button" className="m-outline" onClick={onAdd}>{t(button)}</button>
    </div>
  );
}

/** Where else to begin, under the lists. */
function More({ t }: { t: Words }) {
  const [busy, setBusy] = useState(false);
  const make = async () => {
    setBusy(true);
    const { makeWorkflow } = await import("./Builder");
    const id = await makeWorkflow(t("wfUntitled"));
    setBusy(false);
    if (id) broadcast({ type: "open_tools", open: id });
  };
  return (
    <p className="m-wf-offer-more">
      {t("wfRepeated")}
      <button type="button" className="m-link-button" onClick={() => broadcast({ type: "open_tools", open: "" })}>{t("wfBrowseTemplates")}</button>
      <span aria-hidden="true">·</span>
      <button type="button" className="m-link-button" disabled={busy} onClick={() => void make()}>{t("wfFromScratch")}</button>
      <span aria-hidden="true">·</span>
      <GuideLink to="workflows">{t("wfLearnMore")}</GuideLink>
    </p>
  );
}

export function ChannelWorkflows(props: {
  t: Words;
  language: string;
  channel: string;
  changes: boolean;
  names: Record<string, string>;
  // Whom and where one is forwarded to.
  people: { id: string; name: string }[];
  channels: { id: string; name: string; placeName?: string }[];
}) {
  // A guest features and bookmarks no workflow in a channel, a frontline member neither (guest.ts).
  const guest = useGuest();
  const frontline = useFrontline();
  const { t, channel } = props;
  const lists = { featured: useChannelList("featured", channel), bookmarked: useChannelList("bookmarked", channel) };
  const all = useRead<Workflow>("workflows", readWorkflows);
  const [adding, setAdding] = useState<ChannelList | "">("");
  const adds = props.changes && !guest && !frontline;
  const known = lists.featured.known && lists.bookmarked.known;
  const none = known && lists.featured.items.length === 0 && lists.bookmarked.items.length === 0;
  const why = lists.featured.why || lists.bookmarked.why;
  const featuredIDs = new Set(lists.featured.items.map((one) => one.workflow_id));
  const section = (list: ChannelList) => {
    const { items } = lists[list];
    if (items.length === 0) return adds ? <Offer key={list} t={t} list={list} onAdd={() => setAdding(list)} /> : null;
    const { head, about, add } = LISTS[list];
    return (
      <section key={list} className="m-wf-section" aria-label={t(head)}>
        <div className="m-wf-section-head">
          <span><strong>{t(head)}</strong><small>{t(about)}</small></span>
          {adds && <button type="button" className="m-link-button" onClick={() => setAdding(list)}>{t(add)}</button>}
        </div>
        <div className="m-wf-section-lines">
          {items.map((one) => (
            <ChannelWorkflowLine key={`${one.origin ?? ""}${one.id}`} t={t} language={props.language} channel={channel} list={list} one={one}
              known={one.origin ? undefined : all.items.find((workflow) => workflow.id === one.workflow_id)} changes={adds} featured={featuredIDs.has(one.workflow_id)}
              people={props.people} channels={props.channels} names={props.names} />
          ))}
        </div>
      </section>
    );
  };
  return (
    <div className="m-wf-page m-wf-channel">
      {why && <ReadFailed t={t} why={why} words={t("workflowsFailed")} onRetry={() => (lists.featured.again(), lists.bookmarked.again())} />}
      {none && !adds ? <p className="m-empty">{t("wfNoneInChannel")}</p> : known && (
        <>
          {section("featured")}
          {section("bookmarked")}
        </>
      )}
      {adds && known && <More t={t} />}
      {adding && <ChannelWorkflowAdd t={t} channel={channel} list={adding} onClose={() => setAdding("")} />}
    </div>
  );
}
