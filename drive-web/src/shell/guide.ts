// Where the drive's help leads, as the original's leads to its help center:
// the drive's chapter of Leafen's own guide, at a section — never another
// product's help. One place, so a chapter that moves is followed in one line.

const CHAPTER = "https://github.com/leafen-org/leafen/blob/main/docs/guide/drive.md";

/** The drive's chapter, or one of its sections ("cut-copy-and-paste"). */
export const guideUrl = (section?: string): string => (section ? `${CHAPTER}#${section}` : CHAPTER);

/** Leafen's license, in its source. */
export const LICENSE_URL = "https://github.com/leafen-org/leafen/blob/main/LICENSE";

/** Where Leafen's people take questions and ideas. */
export const FEEDBACK_URL = "https://github.com/leafen-org/leafen/discussions";

/** Opens one of these in a tab of its own. */
export const openOutside = (url: string): void => void window.open(url, "_blank", "noopener,noreferrer");
