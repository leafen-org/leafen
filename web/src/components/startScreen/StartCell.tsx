import { useId, type ReactNode, type Ref } from "react";
import { useTranslation } from "react-i18next";
import { cappedCount } from "@/lib/countCap";
import type { PlaceLink } from "@/components/serviceChooser/placeLink";
import css from "./StartScreen.module.css";

/**
 * One place of the start screen, as a phone's home screen draws one: a small
 * icon over its name, the same size however many there are. Its line naming
 * tools of its kind is its tip (lib/iconTips.ts) and its description to the
 * screen's readers. Over the icon's corner stands how much waits unread
 * there, at its foot a dot while a newer version of an app waits. What a press
 * did is said over the room under the name, so saying it moves nothing. With a `link` it is that link itself:
 * the browser opens it, in a tab of its own, and nothing here waits on it.
 */
export function StartCell({ id, name, icon, about, unread = 0, asks = false, updates = false, building, line = "", failed = false, busy = false, chosen = false,
  quiet = false, fixed = false, order, lit, link, onPress, describedBy, cellRef, attributes }: {
  /** The place's id, by which it is moved and its menu opens; none for one that is neither ("앱 더하기"). */
  id?: string;
  name: string;
  icon: ReactNode;
  /** The line naming tools of its kind. */
  about?: string;
  /** How many notices wait unread there, or, with `asks`, requests for an answer. */
  unread?: number;
  asks?: boolean;
  /** A newer version of the app waits for the server's administrator. */
  updates?: boolean;
  /** A service still being built: drawn quieter, with these words over its icon. */
  building?: string;
  /** What a press did, "" for nothing. */
  line?: string;
  failed?: boolean;
  busy?: boolean;
  /** Its menu is open. */
  chosen?: boolean;
  /** Its name in the quieter ink: the place that adds an app, and a service never on here. */
  quiet?: boolean;
  /** It stays where it is, after those the person moves. */
  fixed?: boolean;
  /** Where it is drawn among the cells, where that isn't as they come (OfferedService.tsx). */
  order?: number;
  /**
   * What the search's keys light it by (StartScreen.tsx): the key it is known by, the id its press has, and whether it
   * is lit now. Lit by them, it is no stop of the Tab key's: the keys stay in the search, where a word's first letter
   * typed through an input method goes in whole, which one typed on a place would not.
   */
  lit?: { key: string; id: string; now: boolean };
  link?: PlaceLink | null;
  onPress(): void;
  /** How the keys move it and open its menu, said once for the grid. */
  describedBy?: string;
  cellRef?: Ref<HTMLDivElement>;
  attributes?: Record<`data-${string}`, string | boolean | undefined>;
}) {
  const { t } = useTranslation("desktopLanding");
  const own = useId();
  // A service's name, a word of Leafen's own: read whole, however long it is in the language shown.
  const ours = id !== undefined && !id.startsWith("app:");
  const described = [building ? `${own}-building` : "", about ? `${own}-about` : "", unread ? `${own}-unread` : "",
    updates ? `${own}-updates` : "", describedBy ?? ""].filter(Boolean).join(" ") || undefined;
  const inside = (
    <>
      <span className={css.icon} data-start-icon="">
        <span className={busy ? `${css.picture} ${css.opening}` : css.picture} aria-hidden="true">{icon}</span>
        {building ? <span id={`${own}-building`} className={css.building}>{building}</span> : null}
        {unread > 0 ? <span className={css.unread} aria-hidden="true" data-start-unread={unread}>{cappedCount(unread)}</span> : null}
        {updates ? <span className={css.updates} aria-hidden="true" data-start-updates /> : null}
      </span>
      <span className={ours ? `${css.name} ${css.ours}` : css.name}>{name}</span>
    </>
  );
  const pressed = {
    className: css.press, id: lit?.id, tabIndex: lit ? -1 : undefined, "data-start-press": "", "data-lit": lit?.now ? "" : undefined, "data-chosen": chosen ? "" : undefined, "data-quiet": quiet ? "" : undefined, "data-building": building ? "" : undefined,
    "aria-label": name, "aria-describedby": described, "aria-keyshortcuts": id ? "Shift+F10 Alt+Shift+ArrowLeft Alt+Shift+ArrowRight" : undefined,
    "data-icon-tip": about, "data-tip-side": about ? "top" as const : undefined, ...attributes,
  };
  return (
    <div ref={cellRef} className={css.cell} style={order === undefined ? undefined : { order }} role="listitem" data-start-cell="" data-start-place={fixed ? undefined : id} data-start-key={lit?.key}>
      {link ? <a {...link} {...pressed} draggable={false}>{inside}</a>
        : <button type="button" {...pressed} aria-busy={busy || undefined} disabled={busy} onClick={onPress}>{inside}</button>}
      {about ? <span id={`${own}-about`} hidden>{about}</span> : null}
      {unread ? <span id={`${own}-unread`} hidden>{t(asks ? "start.requests" : "start.unread", { count: unread })}</span> : null}
      {updates ? <span id={`${own}-updates`} hidden>{t("start.updateWaits")}</span> : null}
      <span className={failed ? `${css.line} ${css.failed}` : css.line} role={failed ? "alert" : "status"} title={line || undefined}>{line}</span>
    </div>
  );
}
