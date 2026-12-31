import { useMemo, useState } from "react";
import type { GraphBlock } from "@/contentGraph";
import { LockIcon } from "@/icons/leafen/lockIcons";
import { useTranslation } from "react-i18next";
import { heldIdOf, heldSitesOf, readPageHeldAgain, usePageHeld, type PageHeld } from "@/lib/heldThings";
import type { HeldOnPage } from "@/bringInWire.generated";
import type { Session } from "@/types";
import { nameTold, siteNamed } from "../bringIn/addressSite";
import { askHeld, type HeldShown } from "../bringIn/HeldAsk";
import { EMBED_DEFAULT_HEIGHT } from "./embedServices";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import styles from "./HeldFrame.module.css";

const appBlock = (block: GraphBlock) => block.type === "embed" && block.content.service === "app";

/** Whether a block shows something that came in turned off, and nothing of its own since. */
export function blockHeld(block: GraphBlock) {
  const { content } = block;
  if (!content.held || typeof content.url === "string" && content.url || content.fileId || content.props) return false;
  return Boolean(heldIdOf(content)) || heldSitesOf(content) !== null;
}

/**
 * A block's content with what an open thing was back in it, for the screens
 * that draw it; the block itself goes on naming the thing by its ID, which a
 * change made of the drawn block keeps.
 */
export function useHeldBlock(adapter: NativeEditorGraphAdapter, block: GraphBlock) {
  const id = heldIdOf(block.content);
  const page = usePageHeld(adapter.session, adapter.pageId, Boolean(id));
  const thing = id ? page.things.get(id) : undefined;
  const value = thing?.thing.state === "open" ? thing.value : undefined;
  const opened = useMemo(() => {
    if (!value) return null;
    const drawn: GraphBlock = { ...block, content: { ...value, ...block.content } };
    const own = (given: GraphBlock) => given.id === block.id ? block : given;
    return { block: drawn, adapter: { ...adapter, updateBlock: (given: GraphBlock, content: Record<string, unknown>) => adapter.updateBlock(own(given), content) } };
  }, [adapter, block, value]);
  return { state: page.state, thing, opened };
}

/** A block and what changes it as they are drawn: of one that was turned on, with what it was. For its menu. */
export function useDrawnBlock(adapter: NativeEditorGraphAdapter, block: GraphBlock) {
  const { opened } = useHeldBlock(adapter, block);
  return opened ?? { adapter, block };
}

const SHOWN: Readonly<Record<string, HeldShown>> = { image: "picture", video: "video", audio: "audio", pdf: "pdf", file: "file" };

/** A block whose screen, picture, file or app came in turned off, in the room it would take. */
export function HeldFrame({ adapter, block, thing, state }: { adapter: NativeEditorGraphAdapter; block: GraphBlock; thing?: HeldOnPage; state: PageHeld["state"] }) {
  const app = appBlock(block), given = block.content.height;
  const height = block.type === "embed" && !app ? typeof given === "number" && given > 0 ? given : EMBED_DEFAULT_HEIGHT : undefined;
  return <HeldPlace session={adapter.session} pageId={adapter.pageId} shown={app ? "app" : SHOWN[block.type] ?? "screen"} name={app ? String(block.content.name || block.content.block || "") : ""}
    sites={heldSitesOf(block.content)} thing={thing} state={state} height={height} />;
}

/**
 * What stands where something that came in turned off would show: what it is
 * and whose, and a press that asks to turn it on. To someone who may not, or
 * where the organization keeps it off, there is nothing to press and it says
 * why. It reaches nothing outside.
 */
export function HeldPlace({ session, pageId, shown, name = "", sites = null, thing, state, height, fills = false }: {
  /** Nobody, on a published page: they are told what it is alone. */
  session: Session | null; pageId: string; shown: HeldShown; name?: string;
  /** The sites a visitor is told of in the content itself; else they are the thing's. */
  sites?: readonly string[] | null;
  thing?: HeldOnPage; state: PageHeld["state"]; height?: number;
  /** In a box of a height of its own, which it fills. */
  fills?: boolean;
}) {
  const { t } = useTranslation("heldThings");
  const [asking, setAsking] = useState(false);
  const told = sites ?? thing?.thing.to ?? [], site = [...new Set(told.map(siteNamed))].join(", ");
  const title = name ? t(`off.${shown}Named`, { name: nameTold(name) }) : site ? t(`off.${shown}`, { site }) : t(`off.${shown}Alone`);
  const press = async () => {
    if (!thing || !session || asking) return;
    setAsking(true);
    try { await askHeld(session, pageId, [thing], { shown, name }); } finally { setAsking(false); }
  };
  const at = !session ? "visitor" : thing ? thing.thing.state : state === "loading" ? "loading" : state === "failed" ? "failed" : shown === "html" ? "elsewhere" : "gone";
  const mayPress = Boolean(thing?.mayOpen) && at !== "barred" && at !== "gone";
  const words = at === "loading" ? t("reading") : at === "gone" ? t("gone") : title;
  const why = at === "visitor" || at === "loading" || at === "gone" || mayPress ? "" : at === "failed" ? t("readFailed") : at === "barred" ? t("barred") : t(at === "elsewhere" ? "whoTurnsOnHtml" : "whoTurnsOn");
  const inside = <>
    <LockIcon size="empty" className={styles.mark} aria-hidden="true" />
    <span className={styles.title}>{words}</span>
    {why ? <span className={styles.why}>{why}</span> : null}
    {mayPress ? <span className={styles.action}>{t(shown === "app" ? "pressToTurnOn" : "pressToOpen")}</span> : null}
  </>;
  return <div className={fills ? `${styles.frame} ${styles.fills}` : styles.frame} style={{ minHeight: height }} contentEditable={false} data-held-frame={at}>
    {mayPress ? <button type="button" className={styles.press} disabled={asking} onClick={() => void press()}>{inside}</button>
      : <div className={styles.press} role="status">{inside}
        {at === "failed" && session ? <button type="button" className={styles.again} onClick={() => readPageHeldAgain(session, pageId)}>{t("readAgain")}</button> : null}
      </div>}
  </div>;
}
