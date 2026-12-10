import { createContext, useContext } from "react";

export type Theme = "light" | "dark";
export type ThemeContextValue = {
  theme: Theme;
  // True while the theme follows the time of day, false while the visitor's
  // own choice is in effect.
  followsTime: boolean;
  toggleTheme: () => void;
  followTimeOfDay: () => void;
};

// The theme follows the visitor's local clock, which the browser keeps in
// their own time zone: light during the day, dark in the evening and at night.
// index.html has an inline copy of this rule that runs before the first
// paint; keep the hours and the storage key in step with it.
export const DAY_STARTS_AT_HOUR = 6;
export const EVENING_STARTS_AT_HOUR = 18;

// A manual switch lasts until the next sunrise or evening switch, then the
// clock takes over again. Stored as {"theme":"dark","until":<epoch ms>}.
export const THEME_STORAGE_KEY = "jobira-theme-override";

// The provider lives in components/jobira/theme.tsx.
export const ThemeContext = createContext<ThemeContextValue | undefined>(undefined);

export function themeForTime(now: Date = new Date()): Theme {
  const hour = now.getHours();
  return hour >= DAY_STARTS_AT_HOUR && hour < EVENING_STARTS_AT_HOUR ? "light" : "dark";
}

// The next moment the time-of-day theme changes, in local time.
export function nextThemeChange(now: Date = new Date()): Date {
  const next = new Date(now);
  next.setMinutes(0, 0, 0);
  const hour = now.getHours();

  if (hour < DAY_STARTS_AT_HOUR) {
    next.setHours(DAY_STARTS_AT_HOUR);
  } else if (hour < EVENING_STARTS_AT_HOUR) {
    next.setHours(EVENING_STARTS_AT_HOUR);
  } else {
    next.setDate(next.getDate() + 1);
    next.setHours(DAY_STARTS_AT_HOUR);
  }

  return next;
}

type Override = { theme: Theme; until: number };

export function readOverride(now: Date = new Date()): Override | null {
  try {
    const raw = window.localStorage.getItem(THEME_STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<Override>;
    if ((parsed.theme === "light" || parsed.theme === "dark") && typeof parsed.until === "number" && parsed.until > now.getTime()) {
      return { theme: parsed.theme, until: parsed.until };
    }
  } catch {
    // Storage blocked or a malformed value: fall back to the clock.
  }
  return null;
}

export function writeOverride(override: Override | null) {
  try {
    if (override) window.localStorage.setItem(THEME_STORAGE_KEY, JSON.stringify(override));
    else window.localStorage.removeItem(THEME_STORAGE_KEY);
  } catch {
    // Without storage the choice still applies until the page is reloaded.
  }
}

export function currentTheme(now: Date = new Date()): { theme: Theme; followsTime: boolean } {
  if (typeof window === "undefined") return { theme: "light", followsTime: true };
  const override = readOverride(now);
  return override ? { theme: override.theme, followsTime: false } : { theme: themeForTime(now), followsTime: true };
}

export function useTheme() {
  const context = useContext(ThemeContext);
  if (!context) throw new Error("useTheme must be used inside ThemeProvider");
  return context;
}
