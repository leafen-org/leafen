// An item's thread, as Slack's: "코멘트 추가" in the item's window turns it
// to the thread — back to the item, the item's name, what threads on items
// are for, the comments and the box to write in. Opened at once when the
// reader came to the item from a comment (their activity).
import { TalkView, type useComments } from "../Comments";
import { ReadFailed } from "../FailedLine";
import * as I from "../icons";
import { CellView, useList } from "./Cell";
import { primaryOf, type Column, type Item } from "./model";

export function ItemTalk(props: { item: Item; columns: Column[]; file: string; owner: boolean; comments: ReturnType<typeof useComments>; onBack: () => void; onClose: () => void }) {
  const list = useList();
  const { t } = list;
  const name = primaryOf(props.columns);
  return (
    <aside className="m-item-pane m-item-talk" aria-label={t("thread")}>
      <div className="m-dialog-head">
        <button type="button" className="m-icon-button" aria-label={t("backToItem")} title={t("backToItem")} onClick={props.onBack}><I.ArrowLeft size={18} /></button>
        <h2>{t("thread")}</h2>
        <span className="m-item-talk-of">
          <I.ListTable size={14} />
          {props.item.cells[name.id] === undefined ? t("untitledItem") : <CellView column={name} item={props.item} />}
        </span>
        <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
      </div>
      <div className="m-item-body">
        <div className="m-item-talk-about">
          <strong><I.BulletList size={14} /> {t("itemThreadsAll")}</strong>
          <p>{t("itemThreadsAbout")}</p>
        </div>
        {props.comments.why && !props.comments.talks && <ReadFailed t={t} why={props.comments.why} words={t("commentsFailed")} onRetry={props.comments.again} />}
        {props.comments.talks && <TalkView
          t={t}
          language={list.language}
          me={list.me}
          names={list.named.users}
          file={props.file}
          owner={props.owner}
          talk={props.comments.at(props.item.id)[0]}
          anchor={props.item.id}
          put={props.comments.put}
          placeholder={t("itemThreadPlaceholder")}
        />}
      </div>
    </aside>
  );
}
