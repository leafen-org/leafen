import type { ReactNode } from "react";
import {
  ArrowBendUpRightIcon, ArrowDown, ArrowsLeftRight, ArrowUpRightIcon, BracesIcon, CaptionIcon, CodeCopyIcon, CodeWrapIcon, CommentIcon, ComposeIcon, Copy, DotsHorizontal, DownloadCircleIcon,
  ExpandDiagonalIcon, FileText, GridIcon, ImageReplaceIcon, LinkIcon, MergeCsvIcon, LinkPlusIcon, LockIcon, OpenInNew, PaintRollerIcon, PresentIcon, SmileIcon, SuggestEditIcon, SyncOffIcon,
  TableFitWidthIcon, Trash, TurnIntoIcon, ZoomInIcon, ArchiveIcon, CloudUploadIcon, SidePeekIcon, FullPagePeekIcon, Star, ImageAlignIcon, QuoteSizeIcon, ClickEffectIcon,
} from "@/icons/leafen";
import { LightningIcon } from "@/icons/leafen/databaseIcons";

// Each row's mark in the block menu: the loop
// to turn into, a roller for color, link, duplicate, ↱ to move, the bin, a
// speech bubble to comment; an image's: a loop to replace, duplicate to copy
// it, an arrow in a circle to download, its caption, a chain with a plus, ….
export const ACTION_ICONS: Record<string, ReactNode> = {
  turn: <TurnIntoIcon size="regular" />,
  color: <PaintRollerIcon size="regular" />,
  "copy-link": <LinkIcon size="regular" />,
  "copy-links": <LinkIcon size="regular" />,
  duplicate: <Copy size="regular" />,
  "duplicate-empty": <Copy size="regular" />,
  move: <ArrowBendUpRightIcon size="regular" />,
  delete: <Trash size="regular" />,
  comment: <CommentIcon size="regular" />,
  suggest: <SuggestEditIcon size="regular" />,
  present: <PresentIcon size="regular" />,
  "turn-database": <TurnIntoIcon size="regular" />,
  "to-table": <TurnIntoIcon size="regular" />,
  "table-database": <TurnIntoIcon size="regular" />,
  "fit-width": <TableFitWidthIcon size="regular" />,
  synced: <SyncOffIcon size="regular" />,
  "unsync-all": <SyncOffIcon size="regular" />,
  download: <DownloadCircleIcon size="regular" />,
  // "Drive에 사본 저장": a cloud with an arrow up.
  "save-copy-to-drive": <CloudUploadIcon size="regular" />,
  "copy-image": <Copy size="regular" />,
  caption: <CaptionIcon size="regular" />,
  "copy-source": <LinkIcon size="regular" />,
  imageLink: <LinkPlusIcon size="regular" />,
  more: <DotsHorizontal size="regular" />,
  openWith: <GridIcon size="regular" />,
  "all-documents": <FileText size="regular" />,
  replace: <ImageReplaceIcon size="regular" />,
  "view-original": <ArrowUpRightIcon size="regular" />,
  "full-screen": <ZoomInIcon size="regular" />,
  // "이름 바꾸기" of a page's, a database's and a file's block: the pencil in a
  // square (its "compose": a sub-page's and a file's menu, a full-page
  // database's "추가 옵션", and a database row's ⌘/ menu), the mark of the
  // sidebar's new page and its rows' rename too; a teamspace's name edited in
  // place keeps its pencil on a line.
  rename: <ComposeIcon size="regular" />,
  "edit-icon": <SmileIcon size="regular" />,
  lock: <LockIcon size="regular" />,
  // A database block's "페이지로 열기": the two arrows out to the upper right
  // and the lower left, its view toolbar's and its view menu's "전체 페이지로
  // 열기" mark; a peek's "전체 페이지로 열기" keeps the other diagonal (OpenAsPage).
  "open-page": <ExpandDiagonalIcon size="regular" />,
  "open-tab": <OpenInNew size="regular" />,
  // A page or database block's favorite, side peek and archive rows, drawn as the sidebar menu draws them.
  favorite: <Star size="regular" />,
  "open-side": <SidePeekIcon size="regular" />, "open-full": <FullPagePeekIcon size="regular" />,
  archive: <ArchiveIcon size="regular" />,
  "turn-mention": <TurnIntoIcon size="regular" />,
  // A code block's rows: "</>" in a square, ↵, { }, a bolt.
  "copy-code": <CodeCopyIcon size="regular" />,
  "code-wrap": <CodeWrapIcon size="regular" />,
  language: <BracesIcon size="regular" />,
  "code-format": <LightningIcon size="regular" />,
  // A file block's "맞춤": a box at the left between two lines, whatever its alignment.
  align: <ImageAlignIcon align="left" size="regular" />,
  "merge-csv": <MergeCsvIcon size="regular" />,
  // "텍스트 방향", arrows both ways as its "자동 감지", in every language.
  direction: <ArrowsLeftRight size="regular" />,
  // The phone sheet's "아래에 삽입", an arrow down.
  "insert-below": <ArrowDown size="regular" />,
  // A quote's "인용 크기", which takes a list's "목록 형식" place; a list draws its own.
  listFormat: <QuoteSizeIcon size="regular" />,
  // A button's "효과 클릭", a tapping hand.
  clickEffect: <ClickEffectIcon size="regular" />,
};
