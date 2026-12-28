import type { CSSProperties } from "react";
import { System } from "@wailsio/runtime";

/**
 * True on macOS, where the window uses a hidden-inset title bar.
 * `System.IsMac()` reads `window._wails.environment`, which the runtime may
 * not have filled in yet when this module is first evaluated (seen as "Ctrl K"
 * and a missing traffic-light gap on some launches), so the WebKit user agent
 * is used as a fallback. WebView2 (Windows) and WebKitGTK never report "Mac".
 */
export const isMac = System.IsMac() || /Macintosh|Mac OS X/.test(navigator.userAgent);

/**
 * Column headers double as the window's drag area (there is no title bar on
 * macOS). Interactive children must set `--wails-draggable: no-drag`.
 * A header that wraps (large zoom) grows.
 */
export const headerClass = isMac ? "min-h-14 pt-3" : "min-h-12";
export const dragStyle = { "--wails-draggable": "drag" } as CSSProperties;
export const noDragStyle = { "--wails-draggable": "no-drag" } as CSSProperties;
