import chromeStyles from "@/components/WorkspaceSettingsChrome.module.css";
import profileStyles from "@/components/WorkspaceSettingsProfile.module.css";
import responsiveStyles from "@/components/WorkspaceSettingsResponsive.module.css";
import securityStyles from "@/components/WorkspaceSettingsSecurity.module.css";
import storagePolicyStyles from "@/components/WorkspaceSettingsStoragePolicy.module.css";
import phoneStyles from "./AccountSettingsPhone.module.css";
import touchStyles from "./AccountSettingsTouch.module.css";

const sources: Array<Record<string, string>> = [
  chromeStyles,
  profileStyles,
  securityStyles,
  storagePolicyStyles,
  responsiveStyles,
  phoneStyles,
  touchStyles,
];
const keys = new Set(sources.flatMap((source) => Object.keys(source)));

export const styles = Object.fromEntries(
  [...keys].map((key) => [
    key,
    sources.map((source) => source[key]).filter(Boolean).join(" "),
  ]),
) as Record<string, string>;
