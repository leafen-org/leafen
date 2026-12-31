import { CheckIcon } from "@/icons/leafen";
import { NativePickerOption, useNativeAutocomplete } from "@/lib/nativeAutocomplete";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { placeAround, popoverAnchorOf, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { touchScreen } from "@/lib/screenKind";
import { ownWords } from "@/lib/textDirection";
import { useRef, type ReactNode } from "react";
import { createPortal } from "react-dom";
import listStyles from "../import/CsvImportPlacePicker.module.css";

export type PickRow = { id: string; name: string; within?: string; mark?: ReactNode };

/** A list with a search over it, opened under a field of the window: the places a part may go, the people who may take a role. */
export function BringInPick({ field, rows, chosen, label, search, none, words, onWords, onChoose, onClose }: {
  field: HTMLElement;
  rows: readonly PickRow[];
  chosen: string;
  label: string;
  search: string;
  /** Said where nothing is listed: none found, or a read that failed. */
  none: string;
  words: string;
  onWords(words: string): void;
  onChoose(row: PickRow): void;
  onClose(): void;
}) {
  const popover = useRef<HTMLDivElement>(null), input = useRef<HTMLInputElement>(null), list = useRef<HTMLDivElement>(null);
  const layer = useOverlayLayer(true, { kind: "picker", ref: popover, onEscape: onClose, onOutsidePress: onClose });
  const placement = usePopoverPlacement(popover, (measured, viewport) => placeAround(popoverAnchorOf(field), measured, viewport, { gap: 4 }), [field, rows.length], undefined, false);
  const picker = useNativeAutocomplete({ items: [...rows], query: words, onQuery: onWords, inputRef: input, listRef: list, popoverRef: popover,
    keyOf: (row) => row.id, textOf: (row) => row.name, onPick: onChoose, onClose, label: search, commitTab: false });
  return createPortal(
    <div ref={popover} className={listStyles.popover} role="dialog" aria-label={label} onKeyDown={layer.onKeyDown} data-csv-location-picker="" data-bring-in-pick=""
      style={{ ...popoverPlacementStyle(placement), width: field.getBoundingClientRect().width, maxHeight: 320, zIndex: layer.zIndex }}>
      <label className={listStyles.search}>
        <input {...picker.inputProps} ref={input} autoFocus={!touchScreen()} placeholder={search} />
      </label>
      <div {...picker.listBoxProps} ref={list} className={listStyles.popoverList}>
        {rows.map((row) => (
          <NativePickerOption key={row.id} state={picker.state} itemKey={row.id} className={listStyles.popoverItem} data-placed={row.within ? "true" : undefined} data-bring-in-choice={row.id}>
            {({ labelProps, placeProps }) => <>
              {row.mark ? <span className={listStyles.glyph} aria-hidden="true">{row.mark}</span> : null}
              <span>
                <span {...labelProps} {...ownWords()}>{row.name}</span>
                {row.within ? <small {...placeProps} {...ownWords()}>{row.within}</small> : null}
              </span>
              {row.id === chosen ? <CheckIcon size="small" aria-hidden="true" className={listStyles.chosen} /> : null}
            </>}
          </NativePickerOption>
        ))}
        {rows.length ? null : <div className={listStyles.popoverEmpty}>{none}</div>}
      </div>
    </div>,
    document.body,
  );
}
