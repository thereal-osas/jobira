import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { currentTheme, nextThemeChange, ThemeContext, writeOverride } from "@/lib/theme";

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState(() => currentTheme());
  const { theme, followsTime } = state;

  useEffect(() => {
    document.documentElement.classList.toggle("dark", theme === "dark");
    document.documentElement.style.colorScheme = theme;
  }, [theme]);

  // Re-check at the next sunrise/evening switch (when a manual choice also
  // expires), and whenever the tab comes back into view, because timers
  // in background tabs and sleeping laptops fire late.
  useEffect(() => {
    const refresh = () =>
      setState((previous) => {
        const next = currentTheme();
        return next.theme === previous.theme && next.followsTime === previous.followsTime ? previous : next;
      });
    const delay = Math.max(1000, nextThemeChange().getTime() - Date.now() + 1000);
    const timer = window.setTimeout(refresh, delay);
    const onVisible = () => {
      if (document.visibilityState === "visible") refresh();
    };
    document.addEventListener("visibilitychange", onVisible);
    window.addEventListener("focus", refresh);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener("visibilitychange", onVisible);
      window.removeEventListener("focus", refresh);
    };
  }, [state]);

  const toggleTheme = useCallback(() => {
    setState((current) => {
      const next = current.theme === "light" ? "dark" : "light";
      writeOverride({ theme: next, until: nextThemeChange().getTime() });
      return { theme: next, followsTime: false };
    });
  }, []);

  const followTimeOfDay = useCallback(() => {
    writeOverride(null);
    setState(currentTheme());
  }, []);

  const value = useMemo(() => ({ theme, followsTime, toggleTheme, followTimeOfDay }), [theme, followsTime, toggleTheme, followTimeOfDay]);

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}
