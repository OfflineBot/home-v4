export const themeCookieName = "theme";

export const themeNames = ["dark", "light", "mellow"] as const;

export type Theme = (typeof themeNames)[number];

export const defaultTheme: Theme = "dark";

export function readTheme(cookieHeader: string | null): Theme {
  const match = cookieHeader?.match(
    new RegExp(`(?:^|;\\s*)${themeCookieName}=([^;]*)`),
  );
  return asTheme(match?.[1]);
}

export function asTheme(value: string | undefined): Theme {
  return themeNames.includes(value as Theme) ? (value as Theme) : defaultTheme;
}

export function applyTheme(theme: Theme) {
  document.documentElement.dataset.theme = theme;
  document.cookie = `${themeCookieName}=${theme}; path=/; max-age=31536000; samesite=lax`;
}
