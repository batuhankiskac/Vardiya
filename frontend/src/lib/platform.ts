import type { CSSProperties } from "react";
import { System } from "@wailsio/runtime";

/** True on macOS, where the window uses a hidden-inset title bar. */
export const isMac = System.IsMac();

/**
 * Column headers double as the window's drag area (there is no title bar on
 * macOS). Interactive children must set `--wails-draggable: no-drag`.
 */
export const headerClass = isMac ? "h-12 pt-3" : "h-10";
export const dragStyle = { "--wails-draggable": "drag" } as CSSProperties;
export const noDragStyle = { "--wails-draggable": "no-drag" } as CSSProperties;
