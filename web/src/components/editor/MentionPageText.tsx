import type { HTMLAttributes } from "react";
import { MiddleTitle } from "../MiddleTitle";
import { PlaceLine } from "../PlaceLine";
import { PageNameVerifiedMark } from "../page/PageNameVerifiedMark";
import { isPageVerified } from "@/lib/pageVerification";
import type { MentionItem } from "./blockPickerModel";
import { PickerArchivedMark } from "./PickerArchivedPage";
import styles from "./editorStyles.generated.module.css";
import { ownWords } from "@/lib/textDirection";

/**
 * A page row's words in the "@", "[[" and "+" menus (MentionMenu): its
 * title on its line — cut at its end, or in its middle once words are
 * searched — with a verified page's mark at the
 * line's end (PageNameVerifiedMark) and an archived page's there too, 4px
 * after the verified one's where it has both, and where it sits on a second
 * line, in its name (rowNameProps).
 */
export function MentionPageText({ item, searched, labelProps, placeProps, descriptionProps }: {
  item: Extract<MentionItem, { kind: "page" }>;
  searched: boolean;
  labelProps: HTMLAttributes<HTMLElement>;
  placeProps: HTMLAttributes<HTMLElement>;
  descriptionProps: HTMLAttributes<HTMLElement>;
}) {
  return (
    <span className={styles.slashText}>
      <span className={styles.slashName} {...labelProps}>
        {searched ? <MiddleTitle title={item.label} /> : <span className={styles.slashNameText} {...ownWords()}>{item.label}</span>}
        <PageNameVerifiedMark page={item.page} place="end" />
        {item.archived ? <PickerArchivedMark place={isPageVerified(item.page) ? "after" : "end"} /> : null}
      </span>
      {item.place?.length ? <PlaceLine className={styles.slashDesc} {...placeProps} place={item.place} />
        : item.description ? <span className={styles.slashDesc} {...descriptionProps}>{item.description}</span> : null}
    </span>
  );
}
