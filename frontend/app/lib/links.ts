export type AppLink = {
  id: number;
  name: string;
  url: string;
  description: string;
  color: string;
  admin_only: boolean;
  position: number;
};

export function linkHost(url: string) {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}
