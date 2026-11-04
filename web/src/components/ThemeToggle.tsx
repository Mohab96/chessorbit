import { useState } from "react";

type Theme = "dark" | "light";

function setTheme(theme: Theme) {
  document.documentElement.dataset.theme = theme;
  document.documentElement.style.colorScheme = theme;
  try {
    localStorage.setItem("postmortem-theme", theme);
  } catch {
  }
  document.querySelector('meta[name="theme-color"]')?.setAttribute(
    "content",
    theme === "light" ? "#f8fafc" : "#020617",
  );
}

export function ThemeToggle({ className = "" }: { className?: string }) {
  const [theme, setCurrentTheme] = useState<Theme>(
    document.documentElement.dataset.theme === "light" ? "light" : "dark",
  );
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
      <span>{modeLabel}</span>
    </button>
  );
}
