// The pictures beside the right-click menu's lines, as the original's: the shared ones where there are, and those
// the shared set hasn't, drawn in the toolbar's strokes.
import type { ReactNode } from "react";
import {
  ComposeIcon, CopyIcon, EditIcon, EyeSlashIcon, FilesIcon, FilterIcon, FormattingIcon, GridIcon, LinkIcon, ListTableIcon, MoreVerticalIcon, OpenInNewIcon,
  PersonIcon, PickOneIcon, PinIcon, PlayIcon, PlusIcon, RotateIcon, SortIcon, TrashIcon, UserGroupIcon,
} from "@leafen/shared-web/icons";
import type { MessageKey } from "../../i18n";
import { ToolMark } from "../icons";

const drawn = (path: string): ReactNode => (
  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden><path d={path} /></svg>
);
const size = 18;
const plus = <PlusIcon size={size} />;
const bin = <TrashIcon size={size} />;
const board = "M9 4h6v3H9zM15 5h3a1 1 0 0 1 1 1v14H5V6a1 1 0 0 1 1-1h3";
const paste = drawn(board);
const table = <ListTableIcon size={size} />;
const hide = <EyeSlashIcon size={size} />;
const more = <MoreVerticalIcon size={size} />;
const rowSize = drawn("M4 4h16M4 20h16M12 8v8M9.5 10 12 7.5l2.5 2.5M9.5 14l2.5 2.5 2.5-2.5");
const columnSize = drawn("M4 4v16M20 4v16M8 12h8M10 9.5 7.5 12l2.5 2.5M14 9.5l2.5 2.5-2.5 2.5");
const comment = <ToolMark name="comment" />;

export const pictures: Partial<Record<MessageKey, ReactNode>> = {
  "menu.cut": drawn("M6.5 9a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM6.5 20a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM8.5 8 20 18M8.5 16 20 6"),
  "menu.copy": <CopyIcon size={size} />, "menu.paste": paste, "menu.pasteSpecial": paste, "menu.pastePlain": drawn(`${board}M9 12h6M12 12v5`), "menu.delete": bin,
  "context.rowAbove": plus, "context.rowsAbove": plus, "context.rowBelow": plus, "context.rowsBelow": plus, "context.columnLeft": plus, "context.columnsLeft": plus,
  "context.columnRight": plus, "context.columnsRight": plus, "context.insertCells": plus, "slides.new": plus,
  "table.deleteRow": bin, "context.deleteRows": bin, "context.removeRows": bin, "table.deleteColumn": bin, "context.deleteColumns": bin, "context.removeColumns": bin,
  "context.deleteCells": bin, "table.delete": bin,
  "context.clearRow": <ToolMark name="clear" />, "context.clearRows": <ToolMark name="clear" />, "context.clearColumn": <ToolMark name="clear" />, "context.clearColumns": <ToolMark name="clear" />,
  "context.hideRow": hide, "context.hideRows": hide, "context.hideColumn": hide, "context.hideColumns": hide, "slides.skip": hide,
  "context.resizeRow": rowSize, "context.resizeRows": rowSize, "context.resizeColumn": columnSize, "context.resizeColumns": columnSize, "table.evenRows": rowSize, "table.evenColumns": columnSize,
  "context.makeTable": table, "table.properties": table, "data.filter": <FilterIcon size={size} />, "tool.insertLink": <LinkIcon size={size} />, "insert.link": <LinkIcon size={size} />, "insert.comment": comment,
  "outline.add": plus, "context.note": drawn("M5 4h14v11l-5 5H5zM14 20v-5h5"), "insert.dropdown": <PickOneIcon size={size} />, "data.validation": drawn("M4 6h9M4 12h6M4 18h5M13 16l2.5 2.5L20 13"),
  "format.conditional": <ToolMark name="fill" />, "context.moreCells": more, "context.moreRows": more, "context.moreColumns": more, "context.more": more,
  "context.sortUp": <SortIcon size={size} />, "context.sortDown": <SortIcon size={size} />, "context.sortTable": <SortIcon size={size} />,
  "context.linkEdit": <EditIcon size={size} />, "context.linkOpen": <OpenInNewIcon size={size} />, "context.linkCopy": <CopyIcon size={size} />,
  "context.linkRemove": drawn("M10 14a4 4 0 0 0 5 .7M14 10a4 4 0 0 0-5-.7M8 10.9 5.8 13a4 4 0 0 0 5.6 5.6l.8-.8M16 13.1l2.2-2.1a4 4 0 0 0-5.6-5.6l-.8.8M4 4l16 16"),
  "context.suggest": <ComposeIcon size={size} />, "format.clear": <ToolMark name="clear" />, "format.options": <FormattingIcon size={size} />,
  "table.pinHeader": <PinIcon size={size} />, "table.merge": <ToolMark name="merge" />, "table.split": drawn("M4 5h16v14H4zM12 5v14M8 9l-2 3 2 3M16 9l2 3-2 3"),
  "context.dictionary": plus, "context.ignore": hide, "slides.background": <ToolMark name="fill" />, "slides.layout": <ToolMark name="layout" />, "slides.theme": <ToolMark name="theme" />,
  "slides.transition": <ToolMark name="transition" />, "context.animate": <PlayIcon size={size} />, "view.guidesMenu": <GridIcon size={size} />,
  "slides.duplicate": <FilesIcon size={size} />, "context.unskip": <PlayIcon size={size} />, "context.textEdit": <ToolMark name="textBox" />, "image.altText": <PersonIcon size={size} />,
  "arrange.order": drawn("M4 4h9v9H4zM11 11h9v9h-9z"), "format.rotate": <RotateIcon size={size} />, "arrange.centre": drawn("M8 8h8v8H8zM12 3v3M12 18v3M3 12h3M18 12h3"),
  "context.alignAcross": <ToolMark name="left" />, "context.alignDown": drawn("M4 4h16M8 8v9h3V8zM14 8v5h3V8z"), "image.removeBackground": <ToolMark name="image" />,
  "table.rowAbove": plus, "table.rowBelow": plus, "table.columnLeft": plus, "table.columnRight": plus, "slides.moveStart": drawn("M5 4h14M12 20V8M7.5 12.5 12 8l4.5 4.5"), "slides.moveEnd": drawn("M5 20h14M12 4v12M7.5 11.5 12 16l4.5-4.5"),
  "arrange.group": <UserGroupIcon size={size} />, "arrange.forward": drawn("M4 4h9v9H4zM11 11h9v9h-9z"), "arrange.backward": drawn("M4 4h9v9H4zM11 11h9v9h-9z"),
  "image.options": <ToolMark name="image" />, "format.borders": <ToolMark name="stroke" />, "image.replace": <RotateIcon size={size} />, "image.reset": <ToolMark name="undo" />, "image.crop": drawn("M7 3v14h14M3 7h14v14"),
};
