import { useEffect, useState } from "react";

type Theme = "dark" | "light";

function setTheme(theme: Theme) {
  document.documentElement.dataset.theme = theme;
  document.documentElement.style.colorScheme = theme;
  try {
    localStorage.setItem("chessorbit-theme", theme);
  } catch {
  }
  document.querySelector('meta[name="theme-color"]')?.setAttribute(
    "content",
    theme === "light" ? "#f8fafc" : "#020617",
  );
  window.dispatchEvent(new CustomEvent("chessorbit-theme-change", { detail: theme }));
}

export function ThemeToggle({ className = "", compact = false }: { className?: string; compact?: boolean }) {
  const [theme, setCurrentTheme] = useState<Theme>(
    document.documentElement.dataset.theme === "light" ? "light" : "dark",
  );
  useEffect(() => {
    const syncTheme = (event: Event) => {
      const next = (event as CustomEvent<Theme>).detail;
      if (next === "light" || next === "dark") setCurrentTheme(next);
    };
    window.addEventListener("chessorbit-theme-change", syncTheme);
    return () => window.removeEventListener("chessorbit-theme-change", syncTheme);
  }, []);
  const nextTheme = theme === "light" ? "dark" : "light";
  const label = `Switch to ${nextTheme} mode`;
  const modeLabel = theme === "light" ? "Light mode" : "Dark mode";

  return (
    <button
      type="button"
      className={`btn btn-ghost inline-flex min-h-10 w-auto items-center justify-center gap-2 px-3 text-sm ${className}`}
      aria-label={label}
      aria-pressed={theme === "light"}
      title={label}
      onClick={() => {
        setTheme(nextTheme);
        setCurrentTheme(nextTheme);
      }}
    >
      <span aria-hidden="true">{theme === "light" ? "☾" : "☀"}</span>
      <span className={compact ? "sr-only" : undefined}>{modeLabel}</span>
    </button>
  );
}
