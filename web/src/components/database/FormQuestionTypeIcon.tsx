import { CheckmarkSquareIcon, ChecklistIcon, LinkIcon, NumbersIcon } from "@/icons/leafen";
import {
  AtIcon, MapPinOutlineIcon, PaperClipIcon, PeopleOutlineIcon, PhoneOutlineIcon, TextJustifyLeftIcon, ViewCalendarIcon,
} from "@/icons/leafen/formQuestionIcons";
import type { PropertyType } from "@/lib/types";
import { PropertyTypeIcon } from "./PropertyTypeIcon";

/**
 * A kind of new question's mark, as a form draws them in the
 * builder's "유형 선택" under "새로운 질문" and in a question's "질문 유형"
 * list: the thin outline set, not the property type's marks, which its
 * "기존 속성" rows keep. A select reads with the choice's mark; any other
 * type keeps its property's.
 */
export function FormQuestionTypeIcon({ type }: { type: PropertyType }) {
  switch (type) {
    case "title":
    case "rich_text": return <TextJustifyLeftIcon aria-hidden="true" />;
    case "select":
    case "multi_select": return <ChecklistIcon aria-hidden="true" />;
    case "date": return <ViewCalendarIcon aria-hidden="true" />;
    case "person": return <PeopleOutlineIcon aria-hidden="true" />;
    case "files": return <PaperClipIcon aria-hidden="true" />;
    case "number": return <NumbersIcon aria-hidden="true" />;
    case "checkbox": return <CheckmarkSquareIcon aria-hidden="true" />;
    case "email": return <AtIcon aria-hidden="true" />;
    case "url": return <LinkIcon size="regular" aria-hidden="true" />;
    case "phone": return <PhoneOutlineIcon aria-hidden="true" />;
    case "place": return <MapPinOutlineIcon aria-hidden="true" />;
    default: return <PropertyTypeIcon type={type} />;
  }
}
