import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { CheckIcon, LockIcon, SidebarChevronDown } from "@/icons/leafen";
import { teamspaceSecurity, type DialogTeamspace } from "@/components/teamspace/teamspaceDialogModel";
import { TeamspacePlaceName } from "@/components/teamspace/TeamspacePlaceName";
import { teamspaceGlyph } from "@/components/teamspace/KeptIconGlyph";
import { placeAround, popoverPlacementStyle, usePopoverPlacement, type PopoverAnchor } from "@/lib/popoverPlacement";
import type { AddPagePlace } from "./addPageWindowStore";
import styles from "./AddPageWindow.module.css";

/**
 * "추가 대상" and the place pressed to choose another, as the head of
 * the add window and of an empty page's database start window draw
 * them: the
 * words and the place 2 apart in at most 240px, the place as wide as its
 * name, shorter where its column is, its mark in a 20px box and its ⌄
 * a filled one in a box as wide as the glyph
 * (arrowChevronSingleDownFillSmall, 8.88 by 14).
 */
export function AddPagePlaceButton({ labelId, place, teamspaces, open, onPress }: {
  labelId?: string;
  place: AddPagePlace;
  /** The teamspaces whose names and marks a place shows. */
  teamspaces: readonly DialogTeamspace[];
  open: boolean;
  onPress: (button: HTMLButtonElement) => void;
}) {
  const { t } = useTranslation("sidebar");
  const placeTeamspace = place.kind === "teamspace" ? teamspaces.find((teamspace) => teamspace.id === place.teamspaceId) : undefined;
  return (
    <span className={styles.placeGroup}>
      <span id={labelId} className={styles.placeLabel}>{t("addWindow.addTo")}</span>
      <button type="button" className={styles.place} aria-haspopup="menu" aria-expanded={open} data-add-page-place
        onClick={(event) => onPress(event.currentTarget)}>
        {placeTeamspace ? <span className={styles.placeGlyph} aria-hidden="true">{teamspaceGlyph(placeTeamspace)}</span>
          : <LockIcon size="regular" aria-hidden="true" />}
        <span className={styles.placeName}>{placeTeamspace
          ? <TeamspacePlaceName name={placeTeamspace.name} isPrivate={teamspaceSecurity(placeTeamspace) === "private"} /> : t("privatePages")}</span>
        <SidebarChevronDown size="tiny" trim aria-hidden="true" />
      </button>
    </span>
  );
}

/** "추가 대상 ⌄": the teamspaces one may add to and the private pages, under a search field (252px). */
export function AddPagePlaceChooser({ anchor, place, places, canAddPrivate, onPick, onClose }: {
  anchor: PopoverAnchor;
  place: AddPagePlace;
  places: readonly DialogTeamspace[];
  canAddPrivate: boolean;
  onPick: (place: AddPagePlace) => void;
  onClose: () => void;
}) {
  const { t } = useTranslation("sidebar");
  const ref = useRef<HTMLDivElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState("");
  // The chooser opens to be searched: its new page's "추가 대상 ⌄"
  // pressed, "z" went into the search.
  useEffect(() => search.current?.focus({ preventScroll: true }), []);
  const position = usePopoverPlacement(ref, (size, viewport) => placeAround(anchor, size, viewport, { gap: 0 }), [anchor], undefined,
    { kind: "picker", inside: () => [anchor.contextElement], onEscape: onClose, onOutsidePress: onClose });
  const needle = query.trim().toLowerCase();
  const privateName = t("privatePages");
  // The place it adds to first, then the private pages and the teamspaces in
  // the sidebar's order.
  const rows: ("private" | DialogTeamspace)[] = [...(canAddPrivate ? ["private" as const] : []), ...places];
  const picked = rows.findIndex((row) => (row === "private" ? place.kind === "private"
    : place.kind === "teamspace" && place.teamspaceId === row.id));
  const ordered = picked > 0 ? [rows[picked], ...rows.slice(0, picked), ...rows.slice(picked + 1)] : rows;
  const shown = ordered.filter((row) => (row === "private" ? privateName : row.name).toLowerCase().includes(needle));
  return (
    <div ref={ref} className={styles.chooser} role="dialog" aria-label={t("addWindow.addTo")} data-add-page-chooser
      style={{ position: "fixed", ...popoverPlacementStyle(position) }}>
      <label className={styles.chooserSearch}>
        <input ref={search} value={query} placeholder={t("addWindow.searchPlaces")} aria-label={t("addWindow.searchPlaces")}
          onChange={(event) => setQuery(event.target.value)} />
      </label>
      <div role="menu" aria-label={t("addWindow.addTo")}>
        {shown.map((row) => {
          if (row === "private") {
            return (
              <button key="private" type="button" role="menuitemradio" aria-checked={place.kind === "private"} className={styles.chooserItem}
                data-add-page-place-choice="private" onClick={() => onPick({ kind: "private" })}>
                <span className={styles.chooserLabel}>
                  <LockIcon size="regular" aria-hidden="true" />
                  <span className={styles.placeName}>{privateName}</span>
                </span>
                {place.kind === "private" ? <CheckIcon size="small" aria-hidden="true" /> : null}
              </button>
            );
          }
          const current = place.kind === "teamspace" && place.teamspaceId === row.id;
          return (
            <button key={row.id} type="button" role="menuitemradio" aria-checked={current} className={styles.chooserItem}
              data-add-page-place-choice={row.id} onClick={() => onPick({ kind: "teamspace", teamspaceId: row.id })}>
              <span className={styles.chooserLabel}>
                <span className={styles.placeGlyph} aria-hidden="true">{teamspaceGlyph(row)}</span>
                <span className={styles.placeName}><TeamspacePlaceName name={row.name} isPrivate={teamspaceSecurity(row) === "private"} /></span>
              </span>
              {current ? <CheckIcon size="small" aria-hidden="true" /> : null}
            </button>
          );
        })}
      </div>
    </div>
  );
}
