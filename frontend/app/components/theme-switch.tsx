import { useEffect, useState } from "react";
import { applyTheme, asTheme, themeNames, type Theme } from "../lib/theme";

const labels: Record<Theme, string> = {
  dark: "Mocha",
  light: "Latte",
  mellow: "Mellow",
};

// Before a sign in nobody knows whose browser this is, so the account default
// cannot decide yet: what is picked here rides along in the cookie until the
// account takes over.
export function ThemeSwitch() {
  const [theme, setTheme] = useState<Theme>("dark");

  useEffect(() => {
    setTheme(asTheme(document.documentElement.dataset.theme));
  }, []);

  return (
    <select
      aria-label="Color theme"
      value={theme}
      onChange={(event) => {
        const next = asTheme(event.target.value);
        applyTheme(next);
        setTheme(next);
      }}
      className="h-7 cursor-pointer rounded-md border border-ui-border bg-transparent px-2 text-xs text-ui-fg-faint outline-none hover:text-ui-fg focus-visible:ring-2 focus-visible:ring-ui-ring"
    >
      {themeNames.map((name) => (
        <option key={name} value={name} className="bg-ui-surface text-ui-fg">
          {labels[name]}
        </option>
      ))}
    </select>
  );
}
