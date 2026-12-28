import { useState } from "react";
import { useTranslation } from "react-i18next";
import { TurnChoiceIcon } from "./BlockIcon";
import { blockSubmenuChoices, blockSubmenuGroups, type BlockSubmenuSource } from "./BlockMenuSubmenu";
import type { BlockTurnChoice } from "./blockTurnInto";
import { storedEditorColor } from "./colorMemory";
import { PhoneStripPanel, StripColorMark, type StripSection } from "./PhoneStripPanel";

/**
 * A line's "전환" and colors from a phone strip, in the keyboard's place
 * (PhoneStripPanel): "전환" heads its cards, in the block menu's parts, with
 * nothing ticked and no "페이지 위치:"; the
 * colors "텍스트 색상" then "배경 색상", from the menu's own choices
 * (blockSubmenuChoices). A choice acts as the block menu's does.
 */
export function BlockStripPanel({ kind, source, onClose, onColor, turnInto }: {
  kind: "turn" | "color"; source: BlockSubmenuSource;
  onClose(): void; onColor(color: string): void; turnInto(choice: BlockTurnChoice): void;
}) {
  const { t } = useTranslation("blockHandle");
  const [recent] = useState(() => storedEditorColor());
  const list = blockSubmenuChoices(kind, source, t, { phone: true, recent: kind === "color" ? recent : null });
  const sections: StripSection[] = blockSubmenuGroups(list.items).map((group, index) => ({
    label: group.label ?? (index === 0 ? list.label : undefined),
    cards: group.items.filter(item => item.turn ? !item.turn.placeIn : item.color).map(item => {
      const turn = item.turn, color = item.backgroundDefault ? "default_background" : item.color;
      return { key: item.id, label: item.label,
        icon: turn ? <TurnChoiceIcon choice={turn} size="large" /> : <StripColorMark color={color!} />,
        run: () => turn ? turnInto(turn) : onColor(item.color!),
        data: { "data-turn-type": turn?.key, "data-block-color-choice": item.color } };
    }),
  })).filter(section => section.cards.length > 0);
  return <PhoneStripPanel kind={kind} label={list.label} sections={sections} onClose={onClose} />;
}
