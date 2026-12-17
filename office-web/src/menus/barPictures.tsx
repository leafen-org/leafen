// The pictures beside the menu bar's lines, as the original's menus draw one
// beside nearly every line: the shared icons where they say it, the toolbar's
// marks for what the toolbar has, and the right-click menu's own (pictures.tsx)
// for the lines the two share. A line the original draws none for has none.
import type { ReactNode } from "react";
import {
  AddPersonIcon, BookmarkIcon, ChartIcon, CheckCircleIcon, ChecklistIcon, CommentIcon, CopyIcon, DividerIcon, DownloadIcon, EditIcon, EmojiIcon,
  EyeIcon, FileIcon, FilesIcon, FilterIcon, FolderOpenIcon, FullScreenIcon, GlobeIcon, GridIcon, HelpIcon, HistoryIcon, InfoIcon, KeyboardIcon,
  LabelIcon, LinkIcon, ListTableIcon, LockIcon, MicrophoneIcon, MoveIcon, NotificationsIcon, NumberFieldIcon, OfflineIcon, PickOneIcon, PlayIcon,
  PlusIcon, PrintIcon, SearchIcon, SettingsIcon, ShieldIcon, ShortcutIcon, SortIcon, SparkleIcon, SpeakerIcon, TrashIcon, TrendIcon, UploadIcon,
  VideoIcon, ZoomInIcon,
} from "@leafen/shared-web/icons";
import type { MessageKey } from "../i18n";
import { pictures as rightClick } from "./context/pictures";
import { ToolMark } from "./icons";

const size = 18;
const drawn = (path: string): ReactNode => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden><path d={path} /></svg>
);
const mark = (name: Parameters<typeof ToolMark>[0]["name"]) => <ToolMark name={name} size={size} />;
const page = drawn("M6 3h9l4 4v14H6zM14 3v5h5");
const text = drawn("M5 6V4h14v2M12 4v16M9 20h6");
const sheet = drawn("M4 4h16v16H4zM4 9h16M4 14h16M9 4v16");
const eye = <EyeIcon size={size} />;
const help = <HelpIcon size={size} />;

export const barPictures: Partial<Record<MessageKey, ReactNode>> = {
  ...rightClick,
  // File
  "menu.new": <FileIcon size={size} />, "menu.open": <FolderOpenIcon size={size} />, "slides.import": <UploadIcon size={size} />, "menu.makeCopy": <FilesIcon size={size} />,
  "menu.share": <AddPersonIcon size={size} />, "menu.download": <DownloadIcon size={size} />, "menu.approvals": <CheckCircleIcon size={size} />,
  "menu.labels": <LabelIcon size={size} />, "menu.rename": <EditIcon size={size} />, "menu.move": <MoveIcon size={size} />, "menu.shortcut": <ShortcutIcon size={size} />,
  "menu.trash": <TrashIcon size={size} />, "menu.versions": <HistoryIcon size={size} />, "menu.offline": <OfflineIcon size={size} />,
  "menu.details": <InfoIcon size={size} />, "menu.restrictions": <ShieldIcon size={size} />, "file.language": <GlobeIcon size={size} />, "menu.pageSetup": page,
  "menu.print": <PrintIcon size={size} />, "sheets.settings": <SettingsIcon size={size} />,
  // Edit
  "menu.undo": mark("undo"), "menu.redo": mark("redo"), "menu.selectAll": drawn("M4 4h4M16 4h4v4M20 16v4h-4M8 20H4v-4M4 8v8M20 8v8M8 4h8M8 20h8"),
  "menu.findReplace": <SearchIcon size={size} />, "menu.duplicate": <CopyIcon size={size} />,
  // View
  "menu.mode": <EditIcon size={size} />, "menu.outline": drawn("M4 5h16v14H4zM9 5v14M6 9h1M6 12h1M6 15h1"), "menu.comments": <CommentIcon size={size} />, "editor.present": <PlayIcon size={size} />, "slides.motion": drawn("M5 12h4M3 8h6M3 16h6M13 6l6 6-6 6z"),
  "slides.master": mark("theme"), "view.guidesMenu": <GridIcon size={size} />, "view.snap": drawn("M6 4v8a6 6 0 0 0 12 0V4M6 8h4M14 8h4"),
  "view.zoom": <ZoomInIcon size={size} />, "view.fullScreen": <FullScreenIcon size={size} />, "view.show": eye, "view.freeze": drawn("M4 4h16v16H4zM4 9h16M9 4v16"),
  "view.group": drawn("M4 6h3M4 12h3M4 18h3M10 4v16M13 6h7M13 12h7M13 18h7"), "view.hiddenSheets": <EyeIcon size={size} />,
  // Insert
  "insert.image": mark("image"), "insert.textBox": mark("textBox"), "insert.shape": mark("shape"), "insert.table": <ListTableIcon size={size} />,
  "insert.chart": <ChartIcon size={size} />, "insert.line": mark("drawLine"), "insert.wordArt": drawn("M4 19 9 5h1l5 14M6 14h7M16 19l3-8 3 8"),
  "insert.video": <VideoIcon size={size} />, "insert.audio": <SpeakerIcon size={size} />, "insert.symbol": drawn("M7 20h4v-3a6 6 0 1 1 2 0v3h4"),
  "insert.animation": drawn("M5 12h4M3 8h6M3 16h6M13 6l6 6-6 6z"), "insert.link": <LinkIcon size={size} />, "insert.comment": <CommentIcon size={size} />,
  "slides.new": <PlusIcon size={size} />, "insert.slideNumber": <NumberFieldIcon size={size} />, "insert.placeholder": drawn("M4 4h16v16H4zM8 9h8M8 13h8M8 17h5"),
  "insert.templates": page, "insert.smartChips": drawn("M4 8a4 4 0 0 1 4-4h8a4 4 0 0 1 0 8H8a4 4 0 0 1-4-4zM8 16h8"), "insert.esignFields": drawn("M4 18c3-6 5-6 6-2s3 2 4-1M14 18h6"),
  "insert.drawing": drawn("M4 20l4-1 10-10-3-3L5 16zM14 7l3 3"), "insert.symbols": drawn("M7 20h4v-3a6 6 0 1 1 2 0v3h4"), "insert.equation": drawn("M5 9h6M5 15h6M15 7l4 10M19 7l-4 10"),
  "insert.tabs": drawn("M3 8h6l2-3h10v14H3z"), "insert.horizontalLine": <DividerIcon size={size} />, "insert.break": drawn("M4 4v5h16V4M4 20v-5h16v5M4 12h3M10 12h4M17 12h3"),
  "insert.bookmark": <BookmarkIcon size={size} />, "insert.pageParts": page, "insert.cells": sheet, "insert.rows": drawn("M4 6h16M4 12h16M4 18h16M12 9v6M9 12h6"),
  "insert.columns": drawn("M6 4v16M12 4v16M18 4v16"), "insert.sheet": <PlusIcon size={size} />, "insert.makeTable": <ListTableIcon size={size} />,
  "insert.pivot": drawn("M4 4h16v16H4zM4 9h16M9 4v16M13 13l3 3 3-3"), "insert.function": mark("sum"), "insert.checkbox": <ChecklistIcon size={size} />,
  "insert.dropdown": <PickOneIcon size={size} />, "insert.emoji": <EmojiIcon size={size} />, "insert.note": drawn("M5 4h14v11l-5 5H5zM14 20v-5h5"),
  "insert.headerFooter": page, "insert.diagram": drawn("M10 3h4v4h-4zM4 17h4v4H4zM16 17h4v4h-4zM12 7v5M6 17v-5h12v5"),
  // Format
  "format.text": text, "format.paragraphStyles": text, "format.align": mark("left"), "format.alignment": mark("left"), "format.spacing": mark("spacing"),
  "format.columns": drawn("M4 5h7v14H4zM13 5h7v14h-7z"), "format.lists": mark("bullets"), "format.headersFooters": page, "format.pageNumbers": <NumberFieldIcon size={size} />,
  "format.orientation": drawn("M7 3h10v18H7zM3 9v-2a4 4 0 0 1 4-4"), "format.table": <ListTableIcon size={size} />, "format.image": mark("image"),
  "format.theme": mark("theme"), "format.number": mark("number"), "format.wrap": mark("wrap"), "format.merge": mark("merge"),
  "format.asTable": <ListTableIcon size={size} />, "format.alternating": drawn("M4 4h16v16H4zM4 9h16M4 14h16"), "format.rowHeight": drawn("M4 4h16M4 20h16M12 8v8M9.5 10 12 7.5l2.5 2.5M9.5 14l2.5 2.5 2.5-2.5"),
  "format.columnWidth": drawn("M4 4v16M20 4v16M8 12h8M10 9.5 7.5 12l2.5 2.5M14 9.5l2.5 2.5-2.5 2.5"), "tool.size": drawn("M3 18 7 6l4 12M4.5 14h5M14 18l3-8 3 8"),
  // Slide and Arrange
  "slides.delete": <TrashIcon size={size} />, "slides.move": drawn("M12 4v16M8 8l4-4 4 4M8 16l4 4 4-4"), "slides.editTheme": mark("theme"),
  "arrange.align": mark("left"), "arrange.distribute": drawn("M4 4v16M20 4v16M9 8h6v8H9z"), "arrange.ungroup": drawn("M4 4h7v7H4zM13 13h7v7h-7z"),
  // Data
  "data.optimize": <TrendIcon size={size} />, "data.sort": <SortIcon size={size} />, "data.sortRange": <SortIcon size={size} />, "insert.slicer": <FilterIcon size={size} />,
  "data.protect": <LockIcon size={size} />, "data.unprotect": drawn("M7 11V7a5 5 0 0 1 9.6-2M5 11h14v10H5z"), "data.names": drawn("M4 7h16v10H4zM8 11h8"),
  "data.namedFunctions": mark("sum"), "data.randomize": drawn("M4 7h3l10 10h3M4 17h3l3-3M14 10l3-3h3M17 4l3 3-3 3M17 14l3 3-3 3"),
  "data.columnStats": <ChartIcon size={size} />, "data.cleanUp": <SparkleIcon size={size} />, "data.split": drawn("M4 5h16v14H4zM12 5v14M8 10l-2 2 2 2M16 10l2 2-2 2"),
  // Tools
  "tools.spelling": mark("spell"), "tools.spellCheck": mark("spell"), "tools.wordCount": drawn("M4 6h10M4 12h16M4 18h7M17 4v6M15 6h4"),
  "tools.suggestions": drawn("M4 20l4-1 10-10-3-3L5 16zM16 18h4"), "tools.compare": drawn("M4 4h7v16H4zM13 4h7v16h-7zM7 8h1M16 8h1M7 12h1M16 12h1"),
  "tools.citations": drawn("M6 7h4v6H6zM14 7h4v6h-4zM8 13v3M16 13v3"), "tools.esign": drawn("M4 18c3-6 5-6 6-2s3 2 4-1M14 18h6"), "tools.lineNumbers": <NumberFieldIcon size={size} />,
  "tools.dictionary": <BookmarkIcon size={size} />, "tools.voice": <MicrophoneIcon size={size} />, "tools.voiceNotes": <MicrophoneIcon size={size} />,
  "tools.notifications": <NotificationsIcon size={size} />, "tools.preferences": <SettingsIcon size={size} />, "tools.accessibilitySettings": drawn("M12 5h.01M5 8l7 2 7-2M12 10v4l-3 6M12 14l3 6"),
  "tools.accessibility": drawn("M12 5h.01M5 8l7 2 7-2M12 10v4l-3 6M12 14l3 6"), "editor.dashboard": <TrendIcon size={size} />,
  "tools.suggestionControls": <SparkleIcon size={size} />, "tools.calculation": mark("sum"), "tools.formulaErrors": drawn("M12 4 3 20h18zM12 10v4M12 17h.01"),
  // Lines the original draws a picture for that came later: a document's templates and variables, a sheet's import, moves,
  // prebuilt tables and data extraction, a spreadsheet's chart and the linked objects.
  "insert.blocks": drawn("M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 16.5h7M16.5 13v7"), "chips.variables": drawn("M4 6h16v12H4zM9 9l6 6M15 9l-6 6"),
  "import.line": <UploadIcon size={size} />, "edit.move": <MoveIcon size={size} />, "insert.prebuilt": drawn("M4 4h16v16H4zM4 9h16M9 9v11M15 13.5l1.2 2.4 2.6.4-1.9 1.8.5 2.6"),
  "chips.extract": drawn("M4 6h10M4 12h7M4 18h10M15 9l5 3-5 3"), "chart.fromSheet": sheet, "tools.linkedObjects": <LinkIcon size={size} />,
  // Help
  "menu.searchMenus": <SearchIcon size={size} />, "help.documents": help, "help.spreadsheets": help, "help.presentations": help, "help.training": drawn("M3 9l9-5 9 5-9 5zM7 11v5c3 2 7 2 10 0v-5"),
  "help.updates": drawn("M12 4v6M12 14h.01M5 19h14L12 4z"), "help.improve": drawn("M5 4h14v11H9l-4 4zM12 8v3M12 13h.01"), "help.functions": mark("sum"), "menu.shortcuts": <KeyboardIcon size={size} />,
};
