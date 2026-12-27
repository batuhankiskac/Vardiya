import { Select } from "../../components/ui/select";
import { localeNames, locales, setLocale, useLocale, useT, type Locale } from "../../i18n";

/**
 * Settings → "Dil / Language": switches the UI language live (no restart).
 * Stored as settings key "ui.language"; Go reads the same key for the tray
 * menu and notifications. Posting/profile data is never translated.
 */
export function LanguageSetting() {
  const t = useT();
  const locale = useLocale();
  return (
    <div className="flex flex-wrap items-center gap-x-6 gap-y-1.5 border-y border-grid py-2.5">
      <div className="min-w-[220px] flex-1">
        <div className="text-[13px] font-semibold">{t("settings.language.label")}</div>
        <div className="text-[12px] text-subtle">{t("settings.language.dataNote")}</div>
      </div>
      <Select
        aria-label={t("settings.language.label")}
        className="w-[200px] shrink-0"
        value={locale}
        onValueChange={(v) => setLocale(v as Locale)}
        options={locales.map((l) => ({ value: l, label: localeNames[l] }))}
      />
    </div>
  );
}
