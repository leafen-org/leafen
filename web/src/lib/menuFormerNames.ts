import { i18next } from "@/i18n";
import { menuDeleteWords } from "./menuDeleteWords";

// The names menu rows and lists went by before their Korean words were
// chosen anew, by the row's key in the catalogs: someone used to one still
// types it, and finds the row by it ("이동" 휴지통으로 옮기기, "테마" every
// row under 모양 및 레이아웃). No screen shows them. A row its own words find comes before one its
// former name alone finds (menuSearch.ts withShownName).

const FORMER_NAMES: Readonly<Record<string, string>> = {
  "blockHandle:menu.copyCode": "코드 복사하기",
  "blockHandle:menu.formatCode": "코드 포맷팅",
  "blockHandle:menu.duplicateWithoutContent": "콘텐츠 제외 복제",
  "blockHandle:menu.suggestEdits": "편집 내용 제안",
  "blockHandle:menu.headerRow": "제목 행", // screen words: not shown
  "blockHandle:menu.headerColumn": "제목 열", // screen words: not shown
  "blockHandle:menu.fitWidth": "너비에 맞추기",
  "blockHandle:menu.presentHere": "여기에서 발표",
  "blockHandle:media.addImageLink": "이미지에 링크 추가하기",
  "blockHandle:media.replace": "바꾸기",
  "blockHandle:media.fit": "맞춤",
  "blockHandle:align.center": "중앙",
  "blockHandle:database.moveToTrash": "휴지통으로 이동",
  "blockHandle:database.openInSidePeek": "사이드 보기에서 열기",
  "rowMenu:themeAndLayout": "테마와 레이아웃",
  "rowMenu:sections.theme": "테마",
  "rowMenu:actions.addToFavorites": "즐겨찾기에 추가",
  "rowMenu:actions.unfavorite": "즐겨찾기 해제",
  "rowMenu:actions.openIn": "다음에서 열기",
  "rowMenu:actions.openInSidePeek": "사이드 보기에서 열기",
  "rowMenu:actions.moveToTrash": "휴지통으로 이동",
  "rowMenu:actions.unarchive": "보관 취소",
  "rowMenu:actions.duplicateWithoutContent": "콘텐츠 제외 복제",
  "rowMenu:actions.copyContents": "페이지 내용 복사하기",
  "rowMenu:actions.customizeLayout": "레이아웃 사용자 지정",
  "rowMenu:actions.presentationMode": "프레젠테이션 모드",
  "rowMenu:customize.pageComments": "페이지 댓글",
  "rowMenu:customize.inlineMinimal": "최소화",
  "topBar:updatesAndAnalytics": "업데이트와 애널리틱스",
  "topBar:undoWiki": "위키 전환 취소",
  "topBar:unlockForEveryone": "모든 사용자에 대해 잠금 해제",
};

let built: Map<string, string> | null = null;

function namesNow(): Map<string, string> {
  if (built) return built;
  const names = new Map<string, string>();
  let whole = true;
  for (const [key, former] of Object.entries(FORMER_NAMES)) {
    const [namespace, path] = key.split(":") as [string, string];
    const shown: unknown = i18next.getResource("ko", namespace, path);
    if (typeof shown === "string") names.set(shown, former);
    else whole = false;
  }
  // A catalog not here yet is read again at the next search.
  if (whole) built = names;
  return names;
}

/** The name a menu row or list shown as `label` had before on a Korean screen, "" for none. */
export function menuFormerName(label: string): string {
  return (i18next.resolvedLanguage ?? i18next.language ?? "").toLowerCase().startsWith("ko") ? namesNow().get(label) ?? "" : "";
}

/** A menu row's shown name with the one it had before and a deleting row's words after it (menuDeleteWords.ts), as its line ends (withShownName). */
export function menuShownNames(label: string): string {
  return [label, menuFormerName(label), ...menuDeleteWords(label)].filter(Boolean).join(" ");
}
