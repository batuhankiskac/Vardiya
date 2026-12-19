/**
 * Theme override. "system" (default) follows the OS via the media query in
 * index.css; "light"/"dark" set data-theme on <html>, which index.css lets
 * win. The choice is mirrored in localStorage so it applies before the first
 * paint, and in the settings table (AppService UI state) so it survives
 * profile resets and travels with backups.
 */
import { AppService } from "./api";
import { dict } from "../i18n";

export type Theme = "system" | "light" | "dark";

const KEY = "vardiya.theme";
const STATE_KEY = "ui.theme";

/** Theme names in the current UI language (getters, so they follow a language switch). */
export const themeLabels: Record<Theme, string> = {
  get system() {
    return dict().labels.theme.system;
  },
  get light() {
    return dict().labels.theme.light;
  },
  get dark() {
    return dict().labels.theme.dark;
  },
};

export function applyTheme(t: Theme): void {
  const root = document.documentElement;
  if (t === "system") root.removeAttribute("data-theme");
  else root.setAttribute("data-theme", t);
}

function valid(v: string | null | undefined): v is Theme {
  return v === "system" || v === "light" || v === "dark";
}

export function currentTheme(): Theme {
  const v = document.documentElement.getAttribute("data-theme");
  return valid(v) ? v : "system";
}

export function setTheme(t: Theme): void {
  applyTheme(t);
  try {
    localStorage.setItem(KEY, t);
  } catch {
    /* storage may be unavailable; the settings copy still works */
  }
  AppService.SetUIState(STATE_KEY, t).catch(() => {});
}

/** Apply the cached theme synchronously, then reconcile with the stored one. */
export function initTheme(): void {
  try {
    const v = localStorage.getItem(KEY);
    if (valid(v)) applyTheme(v);
  } catch {
    /* ignore */
  }
  AppService.GetUIState(STATE_KEY)
    .then((v) => {
      if (valid(v) && v !== currentTheme()) applyTheme(v);
    })
    .catch(() => {});
}
