const DEFAULT_BACKEND_PORT = "8080";

function normalizeConfiguredBaseURL(raw: string | undefined): string | null {
  const value = raw?.trim();
  if (!value) return null;
  if (value === "auto" || value === "same-host") return null;
  return value.replace(/\/$/, "");
}

function browserSameHostBaseURL(): string | null {
  if (typeof window === "undefined") return null;
  const port = process.env.NEXT_PUBLIC_BACKEND_PORT?.trim() || DEFAULT_BACKEND_PORT;
  return `${window.location.protocol}//${window.location.hostname}:${port}`;
}

export function getAPIBaseURL(): string {
  return (
    normalizeConfiguredBaseURL(process.env.NEXT_PUBLIC_API_BASE_URL) ||
    browserSameHostBaseURL() ||
    `http://localhost:${process.env.NEXT_PUBLIC_BACKEND_PORT || DEFAULT_BACKEND_PORT}`
  );
}
