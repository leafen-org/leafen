import {
  AppWindow as PhosphorAppWindow,
  DeviceMobile as PhosphorDeviceMobile,
  Laptop as PhosphorLaptop,
  Monitor as PhosphorMonitor,
  Moon as PhosphorMoon,
  QrCode as PhosphorQrCode,
  Sun as PhosphorSun,
} from "@phosphor-icons/react";
import { PhosphorIconSvg, type LeafenIconProps } from "./iconPrimitives";

// A signed-in device in the account's device table: a laptop for a computer,
// a phone for a phone or tablet.
export const LaptopIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorLaptop} />
);

export const DeviceMobileIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorDeviceMobile} />
);

// A desktop computer's screen: what a touch screen's form view points to.
export const MonitorIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorMonitor} />
);

// Scanning a server's QR code to connect (the phone app's first start).
export const QrCodeIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorQrCode} />
);

// A published site's theme tiles in the site editor: a laptop for the
// system's, a sun for light mode, a moon for dark mode.
export const SunIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorSun} />
);

export const MoonIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorMoon} />
);

// A window of its own, no tabs or address bar: the pages installed as an app
// from the service chooser in a browser.
export const AppWindowIcon = (p: LeafenIconProps) => (
  <PhosphorIconSvg {...p} icon={PhosphorAppWindow} />
);
