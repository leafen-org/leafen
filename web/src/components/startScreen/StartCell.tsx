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
 * there, at its foot a dot while a newer version of an app waits. A service
 * in early access has a small orange dot before its name, said in words in
 * its tip and to the screen's readers. What a press did is said over the room under
 * the name, so saying it moves nothing. With a `link` it is that link itself:
 * the browser opens it, in a tab of its own, and nothing here waits on it.
 */
export function StartCell({ id, name, icon, about, unread = 0, updates = false, building, early, line = "", failed = false, busy = false, chosen = false,
  quiet = false, fixed = false, order, lit, link, onPress, describedBy, cellRef, attributes }: {
  /** The place's id, by which it is moved and its menu opens; none for one that is neither ("앱 더하기"). */
  id?: string;
  name: string;
  icon: ReactNode;
  /** The line naming tools of its kind. */
  about?: string;
  /** How many notices wait unread there. */
  unread?: number;
  /** A newer version of the app waits for the server's administrator. */
  updates?: boolean;
  /** A service still being built: drawn quieter, with these words over its icon. */
  building?: string;
  /** The words of the dot before the name: a service in early access. */
  early?: string;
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
  const described = [building ? `${own}-building` : "", early ? `${own}-early` : "", about ? `${own}-about` : "", unread ? `${own}-unread` : "",
    updates ? `${own}-updates` : "", describedBy ?? ""].filter(Boolean).join(" ") || undefined;
  const inside = (
    <>
      <span className={css.icon} data-start-icon="">
        <span className={busy ? `${css.picture} ${css.opening}` : css.picture} aria-hidden="true">{icon}</span>
        {building ? <span id={`${own}-building`} className={css.building}>{building}</span> : null}
        {unread > 0 ? <span className={css.unread} aria-hidden="true" data-start-unread={unread}>{cappedCount(unread)}</span> : null}
        {updates ? <span className={css.updates} aria-hidden="true" data-start-updates /> : null}
      </span>
      <span className={css.name}>{early ? <span className={css.early} aria-hidden="true" data-early-access-mark="" /> : null}{name}</span>
    </>
  );
  const pressed = {
    className: css.press, id: lit?.id, tabIndex: lit ? -1 : undefined, "data-start-press": "", "data-lit": lit?.now ? "" : undefined, "data-chosen": chosen ? "" : undefined, "data-quiet": quiet ? "" : undefined, "data-building": building ? "" : undefined,
    "aria-label": name, "aria-describedby": described, "aria-keyshortcuts": id ? "Shift+F10 Alt+Shift+ArrowLeft Alt+Shift+ArrowRight" : undefined,
    "data-icon-tip": early && about ? `${early}\n${about}` : early || about, "data-tip-side": about || early ? "top" as const : undefined, ...attributes,
  };
  return (
    <div ref={cellRef} className={css.cell} style={order === undefined ? undefined : { order }} role="listitem" data-start-cell="" data-start-place={fixed ? undefined : id} data-start-key={lit?.key}>
      {link ? <a {...link} {...pressed} draggable={false}>{inside}</a>
        : <button type="button" {...pressed} aria-busy={busy || undefined} disabled={busy} onClick={onPress}>{inside}</button>}
      {early ? <span id={`${own}-early`} hidden>{early}</span> : null}
      {about ? <span id={`${own}-about`} hidden>{about}</span> : null}
      {unread ? <span id={`${own}-unread`} hidden>{t("start.unread", { count: unread })}</span> : null}
      {updates ? <span id={`${own}-updates`} hidden>{t("start.updateWaits")}</span> : null}
      <span className={failed ? `${css.line} ${css.failed}` : css.line} role={failed ? "alert" : "status"} title={line || undefined}>{line}</span>
    </div>
  );
}
