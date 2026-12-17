import { useId, type ReactNode } from "react";
import { IconTipButton } from "@/components/IconTipButton";
import { serviceIconSrcSet, serviceIconUrl, type LeafenService } from "../../../../shared-web/src/serviceIcons";
import css from "./ServiceChooser.module.css";

/**
 * One place of the service chooser's grid, as a computer's app launcher
 * draws one: a large rounded icon over its name, and under the name, on a
 * line kept even while empty so no place moves the row, what a press did.
 * Its line naming tools of its kind shows in a tip as the pointer rests on
 * it or the keyboard brings it into focus, and is the place's description to
 * the screen's readers. A service in early access has its mark on the line
 * under its name while a press says nothing there, and said to the screen's
 * readers after its name. Whatever stands over its icon's corner (the
 * service's other way, ChooserCorner.tsx) comes after it, a button of its own.
 */
export function ChooserCell({ name, icon, about, line = "", failed = false, busy = false, building, mark, onPress, corner, attributes }: {
  name: string;
  /** The picture: a service's own icon, an app's, or the add place's mark. */
  icon: ReactNode;
  /** The line naming tools of its kind, said in its tip. */
  about?: string;
  /** What a press did, "" for nothing. */
  line?: string;
  failed?: boolean;
  /** Pressed, while what it opens comes: marked, and not pressed again. */
  busy?: boolean;
  /** A service still being built: drawn quieter, with these words over its icon. */
  building?: string;
  /** What stands on the line under the name while a press says nothing there: a service's early-access mark. */
  mark?: ReactNode;
  onPress(): void;
  corner?: ReactNode;
  /** The data attributes the screen's readers and checks know a place by. */
  attributes?: Record<`data-${string}`, string | boolean | undefined>;
}) {
  const aboutId = useId();
  const buildingId = useId();
  const markId = useId();
  const marked = Boolean(mark) && !line;
  const inside = (
    <>
      <span className={css.cellIcon}>
        <span className={css.cellPicture} aria-hidden="true">{icon}</span>
        {building ? <span id={buildingId} className={css.badge}>{building}</span> : null}
      </span>
      <span className={css.cellName}>{name}</span>
      <span className={failed ? css.cellLineFailed : marked ? `${css.cellLine} ${css.cellLineMarked}` : css.cellLine}
        role={failed ? "alert" : "status"} title={line || undefined}>
        {marked ? <span id={markId} className={css.cellMark} aria-hidden="true">{mark}</span> : line || "\u00a0"}
      </span>
    </>
  );
  const className = building ? `${css.cellButton} ${css.building}` : css.cellButton;
  return (
    <div className={css.cell}>
      {about ? (
        <>
          <IconTipButton label={name} tip={about} className={className} disabled={busy}
            aria-describedby={[building ? buildingId : "", marked ? markId : "", aboutId].filter(Boolean).join(" ")}
            onClick={() => onPress()} {...attributes}>
            {inside}
          </IconTipButton>
          <span id={aboutId} hidden>{about}</span>
        </>
      ) : (
        <button type="button" className={className} disabled={busy} onClick={() => onPress()} {...attributes}>{inside}</button>
      )}
      {corner}
    </div>
  );
}

/** The largest size the grid draws an icon at, in CSS pixels (ServiceChooser.module.css --cell-icon). */
const GRID_ICON = 96;

/** A service's own icon, at the size the grid draws it and twice that for a sharp screen. */
export function ServiceIcon({ service }: { service: LeafenService }) {
  return <img src={serviceIconUrl(service, GRID_ICON)} srcSet={serviceIconSrcSet(service, GRID_ICON)} alt="" width={GRID_ICON} height={GRID_ICON} draggable={false} />;
}
