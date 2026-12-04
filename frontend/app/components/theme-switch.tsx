import { useEffect, useState } from "react";
import { applyTheme, asTheme, themeNames, type Theme } from "../lib/theme";

const labels: Record<Theme, string> = {
  dark: "Mocha",
  light: "Latte",
  mellow: "Mellow",
};

// Before a sign in nobody knows whose browser this is, so the account default
// cannot decide yet: the flavour picked here rides along in the cookie until
// the account takes over.
export function ThemeSwitch() {
  const [theme, setTheme] = useState<Theme>("dark");

  useEffect(() => {
    setTheme(asTheme(document.documentElement.dataset.theme));
  }, []);

  function choose(next: Theme) {
    applyTheme(next);
    setTheme(next);
  }

  return (
    <div
      className="flex items-center justify-center gap-1 rounded-md border border-ui-border p-1"
      role="group"
      aria-label="Color theme"
    >
      {themeNames.map((name) => (
        <button
          key={name}
          type="button"
          onClick={() => choose(name)}
          aria-pressed={theme === name}
          className={`h-7 flex-1 cursor-pointer rounded px-2 text-xs outline-none focus-visible:ring-2 focus-visible:ring-ui-ring ${
            theme === name
              ? "bg-ui-hover font-medium text-ui-fg"
              : "text-ui-fg-faint hover:text-ui-fg"
          }`}
        >
          {labels[name]}
        </button>
      ))}
    </div>
  );
}
