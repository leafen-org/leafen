import type { ReactNode } from "react";
import { CheckboxValueIcon, LeftAlignedLinesIcon, PhoneIcon, type LeafenIconProps } from "@/icons/leafen";
import {
  AtSignIcon, ChainLinksIcon, DottedCalendarIcon, DottedLinesIcon, EightRaysIcon, HashSignIcon, LetterCaseIcon,
  OutwardArrowIcon, RingedDownTriangleIcon, TwoFilledPeopleIcon,
} from "@/icons/leafen/automationPropertyGlyphs";
import { PropertyIcon, propertyOwnIcon } from "@/components/database/PropertyIcon";
import type { DbProperty } from "@/lib/types";

// The glyph each kind of property heads an edit-property card with, the
// small marks of automationPropertyGlyphs.tsx, a left-aligned text mark,
// a checked box and a phone — not the type marks its property list shows.
const CARD_MARKS: Partial<Record<string, (props: LeafenIconProps) => ReactNode>> = {
  title: LetterCaseIcon,
  rich_text: LeftAlignedLinesIcon,
  number: HashSignIcon,
  select: RingedDownTriangleIcon,
  multi_select: DottedLinesIcon,
  status: EightRaysIcon,
  date: DottedCalendarIcon,
  person: TwoFilledPeopleIcon,
  checkbox: (props) => <CheckboxValueIcon checked {...props} />,
  url: ChainLinksIcon,
  email: AtSignIcon,
  phone: PhoneIcon,
  relation: OutwardArrowIcon,
};

/**
 * The mark an edit-property card heads its row with, 16 across: its kind's
 * small glyph (CARD_MARKS); a property given an icon of its own, or of a kind
 * the card has no glyph of its own for, its property mark (PropertyIcon).
 */
export function EditPropertyCardMark({ property }: { property: DbProperty }) {
  const Mark = propertyOwnIcon(property) ? undefined : CARD_MARKS[property.type];
  return Mark ? <Mark size="small" aria-hidden="true" /> : <PropertyIcon property={property} size="small" />;
}
