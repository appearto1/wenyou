import React, { createContext, useContext, useEffect, useState } from "react";

export type Locale = "zh" | "en";

const STORAGE_KEY = "mtsec_locale";

interface I18nContextValue {
  locale: Locale;
  setLocale: (next: Locale) => void;
  toggleLocale: () => void;
  tx: (zh: string, en: string) => string;
}

const I18nContext = createContext<I18nContextValue>({
  locale: "zh",
  setLocale: () => {},
  toggleLocale: () => {},
  tx: (zh) => zh,
});

export function I18nProvider({ children }: { children: React.ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>(() => {
    try {
      const saved = localStorage.getItem(STORAGE_KEY);
      if (saved === "en" || saved === "zh") return saved;
    } catch {
      // ignore storage errors
    }
    return "zh"; // 默认简体中文
  });

  useEffect(() => {
    document.documentElement.lang = locale === "zh" ? "zh-CN" : "en";
    try {
      localStorage.setItem(STORAGE_KEY, locale);
    } catch {
      // ignore
    }
  }, [locale]);

  const setLocale = (next: Locale) => setLocaleState(next);
  const toggleLocale = () => setLocaleState((prev) => (prev === "zh" ? "en" : "zh"));
  const tx = (zh: string, en: string) => (locale === "zh" ? zh : en);

  return (
    <I18nContext.Provider value={{ locale, setLocale, toggleLocale, tx }}>
      {children}
    </I18nContext.Provider>
  );
}

export function useI18n() {
  return useContext(I18nContext);
}
