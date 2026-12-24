// The window publishing a workflow: its picture, name and what it says of
// itself as people will see it, who may start it; then its link, and a channel
// to have it at the top of, or what starts it. And who may do what with it.
import { useRef, useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { act, acted, sayCant } from "../act";
import { Over } from "../Confirm";
import { GuideLink } from "../guide";
import * as I from "../icons";
import { PeoplePicker } from "../PeoplePicker";
import { PHOTO_MOST_MB, tooHeavy } from "../photoMost";
import { useNameRules } from "../quick";
import { whenLabel } from "../schedule";
import type { Words } from "../words";
import { aboutWorkflow } from "./aboutWorkflow";
import { useKnown } from "./context";
import { PickOne } from "./fields";
import type { Workflow } from "./model";
import { ShareDialog } from "./ShareDialog";
import { startLine, startMoment } from "./startWords";
import { StartsOn, startsItself } from "./StartsOn";
import { Confetti } from "./Confetti";
import { WorkflowMark } from "./WorkflowMark";

/** A picture for a workflow's bot, and putting another on it. */
function usePicture(workflow: Workflow) {
  const [image, setImage] = useState(workflow.image ?? "");
  const put = async (file: File | undefined, t: Words) => {
    if (!file) return;
    if (tooHeavy(file)) return sayCant(t("photoTooLarge", { size: PHOTO_MOST_MB }));
    const form = new FormData();
    form.set("workflow_id", workflow.id);
    form.set("image", file);
    const answer = await acted("workflows.setPhoto", form);
    if (answer.ok) setImage(answer.profile.image_512 ?? "");
  };
  return { image, put };
}

/** A workflow's picture beside its name — how many letters are left in it — and what it says of itself. */
function DetailsFields(props: { picture: ReturnType<typeof usePicture>; title: string; about: string; onTitle: (title: string) => void; onAbout: (about: string) => void }) {
  const { t } = useKnown();
  const file = useRef<HTMLInputElement>(null);
  return (
    <div className="m-wf-details">
      <div className="m-wf-publish-mark">
        <WorkflowMark workflow={{ image: props.picture.image }} size={72} />
        <button type="button" className="m-plain m-small" onClick={() => file.current?.click()}>{t("wfUploadPicture")}</button>
        <input ref={file} type="file" accept="image/*" hidden onChange={(event) => (void props.picture.put(event.target.files?.[0], t), (event.target.value = ""))} />
      </div>
      <div>
        <label className="m-wf-field">
          <span>{t("wfName")}</span>
          <span className="m-wf-counted">
            <input autoFocus maxLength={70} value={props.title} onFocus={(event) => event.target.select()} onChange={(event) => props.onTitle(event.target.value)} />
            <small>{70 - props.title.length}</small>
          </span>
        </label>
        <label className="m-wf-field"><span>{t("wfAbout")}</span><input maxLength={72} placeholder={t("wfNewAbout")} value={props.about} onChange={(event) => props.onAbout(event.target.value)} /></label>
      </div>
    </div>
  );
}

export function PublishDialog(props: { workflow: Workflow; say: (text: string) => void; onClose: () => void; onPublished: () => void; onPermissions: () => void }) {
  const { t, language } = useKnown();
  const { workflow } = props;
  const trigger = workflow.definition?.trigger ?? {};
  const [title, setTitle] = useState(workflow.title);
  const [about, setAbout] = useState(workflow.description);
  const [usable, setUsable] = useState(workflow.usable ?? "everyone");
  const [outside, setOutside] = useState(workflow.outside ?? false);
  const offered = useNameRules().workflowsOutside && usable !== "managers";
  const picture = usePicture(workflow);
  const [going, setGoing] = useState(false);
  // Published: where it is started from ("" for what starts by itself).
  const [done, setDone] = useState<{ link: string; webhook: string; share: string } | null>(null);
  const publish = async () => {
    setGoing(true);
    const named = await act("workflows.update", { workflow_id: workflow.id, title: title.trim(), description: about.trim(), usable, ...(offered ? { outside: String(outside) } : {}) });
    const answer = named ? await acted("workflows.publish", { workflow_id: workflow.id }) : null;
    setGoing(false);
    if (!answer?.ok) return;
    if (title.trim() !== workflow.title) props.say(t("wfRenamed"));
    props.onPublished();
    setDone(publishedAt(answer));
  };
  if (done) return <Published workflow={{ ...workflow, title: title.trim(), description: about.trim(), image: picture.image }} {...done} say={props.say} onClose={props.onClose} />;
  const at = trigger.type === "schedule" ? startMoment(trigger) : null;
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-publish" role="dialog" aria-label={t("wfPublishTitle")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("wfPublishTitle")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <p className="m-dim">{t("wfPublishCheck")}</p>
        <DetailsFields picture={picture} title={title} about={about} onTitle={setTitle} onAbout={setAbout} />
        <h3 className="m-wf-publish-part">{t("wfPermissions")}</h3>
        <WhoField value={usable} onChange={setUsable} />
        {usable === "chosen" && <p className="m-dim">{t("wfChosenInPermissions")}</p>}
        {offered && <OutsideCheck on={outside} onChange={setOutside} />}
        {at && at.getTime() > Date.now() && <p className="m-dim m-wf-next">{t("wfRunsNext", { when: whenLabel(t, language, at) })}</p>}
        <button type="button" className="m-link-button m-wf-more-permissions" onClick={props.onPermissions}>{t("wfMorePermissions")}</button>
        {trigger.type === "link" && <Preview workflow={{ title: title || t("wfUntitled"), description: about, image: picture.image }} />}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={going || !title.trim()} onClick={() => void publish()}>{t("wfPublish")}</button>
        </div>
      </div>
    </Over>
  );
}

/** Where one published is started ("" for what starts by itself), and the address its card goes by in messages. */
export const publishedAt = (answer: { link?: string; webhook?: string; trigger_id?: string }) =>
  ({ link: answer.link ?? "", webhook: answer.webhook ?? "", share: answer.trigger_id ? `/messenger/shortcuts/${answer.trigger_id}` : (answer.link ?? "") });
type PublishedAt = ReturnType<typeof publishedAt>;

/** What was changed published at once, with what is said of it: where it is started, and a channel to have it. */
export function Republished(props: PublishedAt & { workflow: Workflow; say: (text: string) => void; onClose: () => void }) {
  return <Published {...props} />;
}

function OutsideCheck(props: { on: boolean; onChange: (on: boolean) => void }) {
  const { t } = useKnown();
  return (
    <label className="m-wf-check">
      <input type="checkbox" checked={props.on} onChange={(event) => props.onChange(event.target.checked)} />
      <span>{t("wfOutsideToo")}</span>
    </label>
  );
}

function WhoField(props: { value: NonNullable<Workflow["usable"]>; onChange: (value: NonNullable<Workflow["usable"]>) => void }) {
  const { t } = useKnown();
  return (
    <label className="m-wf-field">
      <span>{t("wfWhoMayUse")}</span>
      <select value={props.value} onChange={(event) => props.onChange(event.target.value as "everyone")}>
        <option value="everyone">{t("wfEveryoneHere")}</option>
        <option value="chosen">{t("wfChosenPeople")}</option>
        <option value="managers">{t("wfOnlyManagers")}</option>
      </select>
    </label>
  );
}

/** How it will show, under its words. */
function Preview(props: { workflow: { title: string; description: string; image?: string } }) {
  const { t } = useKnown();
  return (
    <div className="m-wf-field">
      <span>{t("wfPreview")}</span>
      <small className="m-dim">{t("wfPreviewAbout")}</small>
      <Card workflow={props.workflow} />
    </div>
  );
}

/** A workflow's picture, name and what it says of itself ("워크플로 세부정보"), from its builder's head. */
export function DetailsDialog(props: { workflow: Workflow; say: (text: string) => void; onClose: () => void; onKeep: (next: Partial<Workflow>) => void }) {
  const { t } = useKnown();
  const { workflow } = props;
  const [title, setTitle] = useState(workflow.title);
  const [about, setAbout] = useState(workflow.description);
  const picture = usePicture(workflow);
  const { image } = picture;
  const changed = title.trim() !== workflow.title || about.trim() !== workflow.description || image !== (workflow.image ?? "");
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-publish" role="dialog" aria-label={t("wfDetails")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("wfDetails")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <DetailsFields picture={picture} title={title} about={about} onTitle={setTitle} onAbout={setAbout} />
        <Preview workflow={{ title: title || t("wfUntitled"), description: about, image }} />
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={!title.trim()} onClick={() => (changed ? props.onKeep({ title: title.trim(), description: about.trim(), image }) : props.onClose())}>{t("save")}</button>
        </div>
      </div>
    </Over>
  );
}

/** A workflow as a message with its link shows it. */
export function Card(props: { workflow: { title: string; description: string; image?: string; trigger?: string }; onStart?: () => void }) {
  const { t } = useKnown();
  return (
    <div className="m-wf-shown">
      <WorkflowMark workflow={props.workflow} size={36} />
      <span><strong>{props.workflow.title}</strong><small><StartsOn t={t} trigger={props.workflow.trigger} then={aboutWorkflow(t, props.workflow)} /></small></span>
      {!startsItself(props.workflow.trigger) && <button type="button" className="m-green m-small" disabled={!props.onStart} onClick={props.onStart}>{t("wfStart")}</button>}
    </div>
  );
}

function Published(props: PublishedAt & { workflow: Workflow; say: (text: string) => void; onClose: () => void }) {
  const known = useKnown();
  const { t } = known;
  const [channel, setChannel] = useState("");
  // Featured there too, its button in the channel's message box.
  const [feature, setFeature] = useState(false);
  const [sharing, setSharing] = useState(false);
  // The channel it was just added to.
  const [added, setAdded] = useState("");
  if (sharing) return <ShareDialog workflow={props.workflow} link={props.share} say={props.say} onClose={props.onClose} />;
  const address = `${linkOrigin()}${props.link || props.webhook}`;
  const title = t("wfPublished", { name: props.workflow.title });
  // Bookmarked in the channel's Workflows tab, and featured when asked ("채널에 추가").
  const add = async () => {
    const trigger = props.link.split("/").at(-1)!;
    if (!(await act("workflows.bookmarks.add", { channel_id: channel, trigger_ids: trigger }))) return;
    if (feature && !(await act("workflows.featured.add", { channel_id: channel, trigger_ids: trigger }))) return;
    setAdded(channel);
    setChannel("");
    setFeature(false);
  };
  const names = (value: string) => known.names[value] ?? known.channels.find((one) => one.id === value)?.name ?? known.fileTitles[value] ?? value;
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-publish" role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <Confetti />
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        {(props.link || props.webhook) && (
          <div className="m-wf-field">
            <span>{t(props.link ? "wfLinkWord" : "wfWebAddress")}</span>
            <div className="m-wf-row">
              <input readOnly value={address} onFocus={(event) => event.target.select()} />
              <button type="button" className="m-plain" onClick={() => void copyText(address).then((copied) => copied && props.say(t("linkCopied")))}>{t("copyLink")}</button>
            </div>
            <small className="m-dim">{t(props.link ? "wfLinkHelp" : "wfKeepAddress")}</small>
          </div>
        )}
        {props.link ? (
          <>
            <div className="m-wf-field">
              <span>{t("wfAddToChannel")}</span>
              <PickOne label={t("wfAddToChannel")} placeholder={t("wfPickChannel")} choices={known.channels} value={channel} onPick={setChannel} />
            </div>
            {channel && (
              <div className="m-wf-add-there">
                <label className="m-wf-check">
                  <input type="checkbox" checked={feature} onChange={(event) => setFeature(event.target.checked)} />
                  <span>{t("wfFeatureInChannel")}<small>{t("wfFeatureInChannelHelp")}</small></span>
                </label>
                <button type="button" className="m-plain" onClick={() => void add()}>{t("wfAddThere")}</button>
              </div>
            )}
            {added && <p className="m-app-good" role="status"><I.Check size={14} /> {t("wfAddedThere", { channel: names(added) })}</p>}
            <Card workflow={props.workflow} />
          </>
        ) : <p className="m-wf-note"><I.Workflow size={16} /> <span>{startLine(t, known.language, props.workflow.definition?.trigger ?? {}, names)}</span></p>}
        <p><GuideLink to="workflows" marked>{t("wfLearnManage")}</GuideLink></p>
        <div className="m-modal-buttons">
          {props.share && <button type="button" className="m-plain" onClick={() => setSharing(true)}>{t("share")}</button>}
          <button type="button" className="m-green" onClick={props.onClose}>{t("doneWord")}</button>
        </div>
      </div>
    </Over>
  );
}

/** Who edits, starts and copies a workflow ("권한"). */
export function PermissionsDialog(props: { workflow: Workflow; onClose: () => void; onSaved: () => void }) {
  const known = useKnown();
  const { t } = known;
  const { workflow } = props;
  const [managers, setManagers] = useState(workflow.managers ?? []);
  const [chosen, setChosen] = useState(workflow.chosen ?? []);
  const [usable, setUsable] = useState(workflow.usable ?? "everyone");
  const [copyable, setCopyable] = useState(workflow.copyable ?? "everyone");
  // Whether connected organizations find and run it too, where the workspace lets them.
  const [outside, setOutside] = useState(workflow.outside ?? false);
  const offered = useNameRules().workflowsOutside && usable !== "managers";
  const save = async () => {
    const went = await act("workflows.update", { workflow_id: workflow.id, managers: managers.join(","), chosen: JSON.stringify(usable === "chosen" ? chosen : []), usable, copyable,
      ...(offered ? { outside: String(outside) } : {}) });
    if (went) props.onSaved();
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-publish" role="dialog" aria-label={t("wfPermissions")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("wfPermissions")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-wf-field">
          <span>{t("wfManagers")}</span>
          <PeoplePicker t={t} label={t("wfManagers")} placeholder={t("wfPickPeople")} choices={known.people} picked={managers} onPick={setManagers} />
          <small className="m-dim">{t("wfManagersHelp")}</small>
        </div>
        <WhoField value={usable} onChange={setUsable} />
        {usable === "chosen" && <PeoplePicker t={t} label={t("wfChosenPeople")} placeholder={t("wfPickPeople")} choices={known.people} picked={chosen} onPick={setChosen} />}
        {offered && (
          <OutsideCheck on={outside} onChange={setOutside} />
        )}
        <label className="m-wf-field">
          <span>{t("wfWhoMayCopy")}</span>
          <select value={copyable} onChange={(event) => setCopyable(event.target.value as "everyone")}>
            <option value="everyone">{t("wfEveryoneUses")}</option>
            <option value="managers">{t("wfOnlyManagers")}</option>
          </select>
        </label>
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={managers.length === 0 || (usable === "chosen" && chosen.length === 0)} onClick={() => void save()}>{t("save")}</button>
        </div>
      </div>
    </Over>
  );
}
