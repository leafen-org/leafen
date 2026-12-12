import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { interactiveAutomationBlockInsertionPositions } from "@/interactiveAutomationWire.generated";
import type { InsertBlocksAutomationAction } from "@/lib/types";
import { AutomationCardMenu } from "./AutomationActionMenus";
import { ArrowBendUpRightIcon, ArrowLineDownIcon, ArrowLineUpIcon, ArrowTurnDownRightIcon, ChevronDown } from "@/icons/leafen";
import styles from "./automationActionEditor.module.css";
import chipStyles from "./automationHeadChip.module.css";

/** Each place's mark: ↱ over the button, ↳ under it, and an arrow to a line at the page's top or foot. */
function PlacementIcon({ placement }: { placement: string }) {
 const Icon = placement === "button_above" ? ArrowBendUpRightIcon : placement === "page_top" ? ArrowLineUpIcon
  : placement === "page_bottom" ? ArrowLineDownIcon : ArrowTurnDownRightIcon;
 return <Icon size="regular" />;
}

/**
 * Position is part of the insertion card's heading, as in the native setup. Its menu: 180 wide, centered under the chip, each row its place's 20px mark 8 in and words 36 in, the
 * chosen row a ✓ at its end.
 */
export function AutomationInsertionPosition({ action, number, onChange }: {
 action: InsertBlocksAutomationAction; number: number; onChange(action: InsertBlocksAutomationAction): void;
}) {
 const { t } = useTranslation("databaseView");
 const trigger = useRef<HTMLButtonElement>(null);
 const [open,setOpen] = useState(false);
 return <span className={styles.positionWrap}>
  <button ref={trigger} type="button" className={`${styles.positionButton} ${chipStyles.positionChip}`}
   aria-label={t("insertPositionForAction",{number})} aria-haspopup="menu" aria-expanded={open}
   onClick={() => setOpen(value => !value)}>
   <span>{t(`insertPosition.${action.placement ?? "button_below"}`)}</span><ChevronDown size="small" aria-hidden="true" />
  </button>
  {open ? <AutomationCardMenu trigger={trigger} onClose={() => setOpen(false)} width={180} align="center"
   choices={interactiveAutomationBlockInsertionPositions.map(value => ({key:value,label:t(`insertPosition.${value}`),
    icon:<PlacementIcon placement={value} />,chosen:value === (action.placement ?? "button_below"),run:()=>onChange({...action,placement:value})}))} /> : null}
 </span>;
}
