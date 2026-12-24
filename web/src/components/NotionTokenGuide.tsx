import { useTranslation } from "react-i18next";
import { GuidePlayer } from "./guide/GuidePlayer";
import type { LeafenImportWords } from "./notionTokenGuideLeafen";
import { notionTokenGuideScreens, type NotionTokenGuideWords } from "./notionTokenGuideScreens";

type Scene = { title: string; caption: string };

// Animated walkthrough of the Notion token flow, step by step as the import
// screen words it (importDialog:notionSteps), styled to read like a screen
// recording of Notion's developer tools: create a connection, give it the
// pages to move, copy its API token, then put the token into Leafen and pick
// what to move. Scenes are faithful CSS replicas (no bundled screenshots) so
// text stays localized and crisp; the shared guide player plays them.
export default function NotionTokenGuide() {
  const { t } = useTranslation(["notionTokenGuide", "importDialog"]);
  const leafen: LeafenImportWords = {
    windowTitle: t("importDialog:window.title"),
    windowLead: t("importDialog:window.lead"),
    // The window's three steps by hand (NotionImportPanel's), the last named for its press.
    steps: [t("importDialog:wizard.stepLabels.0"), t("importDialog:wizard.stepLabels.1"), t("importDialog:migration.approve")],
    notionStepsTitle: t("importDialog:notionSteps.title"),
    openTokenPage: t("importDialog:openTokenPage"),
    tokenLabel: t("importDialog:tokenLabel"),
    tokenPlaceholder: t("importDialog:tokenPlaceholder"),
    saveToken: t("importDialog:handoff.saveToken"),
    rootPickerTitle: t("importDialog:rootPickerTitle"),
    rootSearch: t("importDialog:rootSearch"),
    rootKindPage: t("importDialog:rootKindPage"),
    back: t("importDialog:wizard.back"),
    next: t("importDialog:wizard.next"),
  };
  // A language the translation passes haven't caught up with keeps the words
  // it has and takes the rest from English, which such a language has loaded
  // beside it, so a word the screens gained never leaves them without it; its
  // scene list goes whole in English until it has one line per screen.
  // English and Korean are complete and take nothing.
  const english = (key: string): object => {
    const words: unknown = t(key, { lng: "en", returnObjects: true });
    return typeof words === "object" && words !== null ? words : {};
  };
  const screens = notionTokenGuideScreens(
    {
      ...english("notionTokenGuide:screen"),
      ...(t("notionTokenGuide:screen", { returnObjects: true }) as NotionTokenGuideWords),
    } as NotionTokenGuideWords,
    leafen,
  );
  const lists: unknown[] = [t("notionTokenGuide:steps", { returnObjects: true }), english("notionTokenGuide:steps")];
  const words = lists.find((list): list is Scene[] => Array.isArray(list) && list.length === screens.length) ?? [];
  return (
    <GuidePlayer
      label={t("notionTokenGuide:region")}
      shows={t("notionTokenGuide:shows")}
      scenes={words.map((scene, index) => ({ ...scene, ...screens[index] }))}
    />
  );
}
