// The screens copy text the one way every app on the server does
// (shared-web/src/copyText.ts): the browser's clipboard, then a hidden text
// box, and where neither copies, the text shown selected to copy by hand.
// The documents are also the Mac and Windows app's page, which adds its own
// clipboard after the page's, and they draw the card in their own layers
// (CopyByHand.tsx), where Escape and a press outside close only it.
import { copyTextWith } from "../../../shared-web/src/copyText";

copyTextWith({ further: writeAppClipboard, byHand: showTextToCopyHere });

export { copyText } from "../../../shared-web/src/copyText";

// The desktop app copies through its own clipboard where WebKit refuses the
// page's: a copy its menu bar or a tab's menu asks for ("현재 페이지 링크 복사"
// clicked there, a tab's "링크 복사") comes with no press in the page, so it
// copies as from a key (2026-11-13: the card showed under "복사됨"). Loaded
// only then, as the card is.
async function writeAppClipboard(text: string): Promise<boolean> {
  try {
    const { packagedComputer } = await import("./desktopMenuCommands");
    if (!packagedComputer()) return false;
    const { Clipboard } = await import("@wailsio/runtime");
    await Clipboard.SetText(text);
    return true;
  } catch {
    return false;
  }
}

async function showTextToCopyHere(text: string, opener: HTMLElement | null): Promise<void> {
  const { showTextToCopy } = await import("@/components/CopyByHand");
  showTextToCopy(text, opener);
}
