import { getAPIBaseURL } from "./api-base";

// In-memory CSRF token to avoid cross-port cookie read issues.
// Set on login, cleared on logout. Persisted in sessionStorage for page refreshes.
let _csrfToken: string | null = typeof window !== "undefined" ? sessionStorage.getItem("csrf_token") : null;

export function setCsrfToken(token: string | null) {
  _csrfToken = token;
  if (typeof window !== "undefined") {
    if (token) sessionStorage.setItem("csrf_token", token);
    else sessionStorage.removeItem("csrf_token");
  }
}

export interface ApiError {
  code: string;
  message: string;
  fields?: Record<string, string>;
  requestId?: string;
}

export interface ApiResponse<T> {
  data?: T;
  error?: ApiError;
}

async function request<T>(
  path: string,
  options: RequestInit = {}
): Promise<ApiResponse<T>> {
  const url = `${getAPIBaseURL()}${path}`;

  const isFormData = typeof FormData !== "undefined" && options.body instanceof FormData;
  const headers: Record<string, string> = {
    ...(isFormData ? {} : { "Content-Type": "application/json" }),
    ...(options.headers as Record<string, string>),
  };

  // Add CSRF token for unsafe methods
  const method = (options.method || "GET").toUpperCase();
  if (method !== "GET" && method !== "HEAD") {
    const csrfToken = getCsrfToken();
    if (csrfToken) {
      headers["X-CSRF-Token"] = csrfToken;
    }
  }

  try {
    const res = await fetch(url, {
      ...options,
      headers,
      credentials: "include",
    });

    const body = await res.json();

    if (!res.ok) {
      return { error: body.error || { code: "unknown", message: "Request failed" } };
    }

    return { data: body };
  } catch (err) {
    return {
      error: {
        code: "network_error",
        message: "Network error. Please check your connection.",
      },
    };
  }
}

export function get<T>(path: string) {
  return request<T>(path, { method: "GET" });
}

export function post<T>(path: string, body?: unknown) {
  const isFormData = typeof FormData !== "undefined" && body instanceof FormData;
  return request<T>(path, {
    method: "POST",
    body: body ? (isFormData ? body : JSON.stringify(body)) : undefined,
  });
}

export function patch<T>(path: string, body?: unknown) {
  return request<T>(path, {
    method: "PATCH",
    body: body ? JSON.stringify(body) : undefined,
  });
}

export function put<T>(path: string, body?: unknown) {
  return request<T>(path, {
    method: "PUT",
    body: body ? JSON.stringify(body) : undefined,
  });
}

export function del<T>(path: string) {
  return request<T>(path, { method: "DELETE" });
}

export function getCsrfToken(): string | null {
  // Prefer the cookie when readable because the backend validates
  // X-CSRF-Token against the current csrf_token cookie. sessionStorage can
  // become stale across tabs/logins while the cookie is already rotated.
  const cookieToken = readCsrfCookie();
  if (cookieToken) {
    if (cookieToken !== _csrfToken) setCsrfToken(cookieToken);
    return cookieToken;
  }

  // Fallback for deployments where the API cookie is not readable by the
  // frontend origin but login returned the token explicitly.
  return _csrfToken;
}

function readCsrfCookie(): string | null {
  if (typeof document === "undefined") return null;
  const match = document.cookie.match(/(?:^|;\s*)csrf_token=([^;]+)/);
  return match ? decodeURIComponent(match[1]) : null;
}
