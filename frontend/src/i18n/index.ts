import React, { createContext, useContext, useEffect, useMemo, useState } from "react";
import type { Phase, TimerMode } from "../types";
import { en } from "./locales/en";
import { SUPPORTED_LOCALES, type LanguageSetting, type Locale, type Messages } from "./types";

export { SUPPORTED_LOCALES };
export type { LanguageSetting, Locale, Messages };

const DICTIONARIES: Partial<Record<Locale, Messages>> = {
  en,
};

const LOCALE_LOADERS: Record<Locale, () => Promise<Messages>> = {
  en: async () => en,
  "zh-CN": () => import("./locales/zh-CN").then((m) => m.zhCN),
  "zh-TW": () => import("./locales/zh-TW").then((m) => m.zhTW),
  ja: () => import("./locales/ja").then((m) => m.ja),
  ko: () => import("./locales/ko").then((m) => m.ko),
};

const pendingLoads = new Map<Locale, Promise<Messages>>();

export function isLocaleLoaded(locale: Locale): boolean {
  return Boolean(DICTIONARIES[locale]);
}

export function loadLocale(locale: Locale): Promise<Messages> {
  const cached = DICTIONARIES[locale];
  if (cached) return Promise.resolve(cached);
  const inflight = pendingLoads.get(locale);
  if (inflight) return inflight;
  const p = LOCALE_LOADERS[locale]()
    .then((dict) => {
      DICTIONARIES[locale] = dict;
      pendingLoads.delete(locale);
      return dict;
    })
    .catch((err) => {
      pendingLoads.delete(locale);
      console.error(`[Maidoro] failed to load locale ${locale}:`, err);
      return en;
    });
  pendingLoads.set(locale, p);
  return p;
}

export function matchBrowserLocale(raw?: string | null): Locale {
  const s = (raw || (typeof navigator !== "undefined" ? navigator.language : "") || "")
    .trim()
    .toLowerCase()
    .replace(/_/g, "-");
  if (!s) return "en";
  if (s.startsWith("zh")) {
    if (s.includes("hant") || s.includes("-tw") || s.includes("-hk") || s.includes("-mo")) {
      return "zh-TW";
    }
    return "zh-CN";
  }
  if (s.startsWith("ja")) return "ja";
  if (s.startsWith("ko")) return "ko";
  return "en";
}

export function resolveLocale(setting?: string | null, effectiveLanguage?: string | null): Locale {
  if (effectiveLanguage && isSupportedLocale(effectiveLanguage)) {
    return effectiveLanguage;
  }
  if (setting && setting !== "system" && isSupportedLocale(setting)) {
    return setting;
  }
  return matchBrowserLocale();
}

export function isSupportedLocale(value: string): value is Locale {
  return (SUPPORTED_LOCALES as string[]).includes(value);
}

export function translate(
  locale: Locale,
  key: keyof Messages,
  params?: Record<string, string | number>,
): string {
  const dict = DICTIONARIES[locale] ?? en;
  let msg = dict[key] ?? en[key] ?? String(key);
  if (params) {
    for (const [k, v] of Object.entries(params)) {
      msg = msg.replaceAll(`{${k}}`, String(v));
    }
  }
  return msg;
}

export function formatDuration(locale: Locale, totalSeconds: number): string {
  const safe = Math.max(0, Math.floor(totalSeconds));
  const hours = Math.floor(safe / 3600);
  const mins = Math.floor((safe % 3600) / 60);
  const secs = safe % 60;
  if (hours > 0) {
    return mins > 0
      ? translate(locale, "duration.hoursMinutes", { h: hours, m: mins })
      : translate(locale, "duration.hours", { h: hours });
  }
  if (mins > 0) {
    return translate(locale, "duration.minutes", { m: mins });
  }
  return translate(locale, "duration.seconds", { s: secs });
}

export function formatWeekday(locale: Locale, dateStr: string): string {
  const parts = dateStr.split("-").map(Number);
  if (parts.length !== 3 || parts.some(Number.isNaN)) return dateStr;
  const d = new Date(parts[0], parts[1] - 1, parts[2]);
  const key = `weekday.${d.getDay()}` as keyof Messages;
  return translate(locale, key);
}

export function formatMonthShort(locale: Locale, monthNum: number): string {
  if (monthNum < 1 || monthNum > 12) return String(monthNum);
  const key = `month.${monthNum}` as keyof Messages;
  return translate(locale, key);
}

export function formatPhaseLabel(locale: Locale, phase: Phase, mode?: TimerMode): string {
  switch (phase) {
    case "focus":
      return mode === "stopwatch" ? translate(locale, "phase.flow") : translate(locale, "phase.focus");
    case "shortBreak":
      return translate(locale, "phase.shortBreak");
    case "longBreak":
      return translate(locale, "phase.longBreak");
    default:
      return translate(locale, "phase.focus");
  }
}

export function formatBondTitle(locale: Locale, level: number): string {
  const lv = Math.max(1, Math.min(5, Math.round(level || 1)));
  return translate(locale, `bond.title.${lv}` as keyof Messages);
}

export interface I18nContextValue {
  locale: Locale;
  t: (key: keyof Messages, params?: Record<string, string | number>) => string;
  formatDuration: (totalSeconds: number) => string;
  formatWeekday: (dateStr: string) => string;
  formatMonthShort: (monthNum: number) => string;
  phaseLabel: (phase: Phase, mode?: TimerMode) => string;
  bondTitle: (level: number) => string;
}

const I18nContext = createContext<I18nContextValue>({
  locale: "en",
  t: (key, params) => translate("en", key, params),
  formatDuration: (s) => formatDuration("en", s),
  formatWeekday: (d) => formatWeekday("en", d),
  formatMonthShort: (m) => formatMonthShort("en", m),
  phaseLabel: (p, mode) => formatPhaseLabel("en", p, mode),
  bondTitle: (lv) => formatBondTitle("en", lv),
});

export const I18nProvider: React.FC<{ locale: Locale; children: React.ReactNode }> = ({
  locale,
  children,
}) => {
  const [rev, setRev] = useState(0);

  useEffect(() => {
    if (typeof document !== "undefined") {
      document.documentElement.lang = locale;
    }
    if (!isLocaleLoaded(locale)) {
      let active = true;
      void loadLocale(locale).then(() => {
        if (active) setRev((n) => n + 1);
      });
      return () => {
        active = false;
      };
    }
  }, [locale]);

  const value = useMemo<I18nContextValue>(
    () => ({
      locale,
      t: (key, params) => translate(locale, key, params),
      formatDuration: (s) => formatDuration(locale, s),
      formatWeekday: (d) => formatWeekday(locale, d),
      formatMonthShort: (m) => formatMonthShort(locale, m),
      phaseLabel: (p, mode) => formatPhaseLabel(locale, p, mode),
      bondTitle: (lv) => formatBondTitle(locale, lv),
    }),
    [locale, rev],
  );
  return React.createElement(I18nContext.Provider, { value }, children);
};

export function useI18n(): I18nContextValue {
  return useContext(I18nContext);
}
