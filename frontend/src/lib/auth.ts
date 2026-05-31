import { get, post, setCsrfToken, type ApiResponse } from "./api-client";

export interface AuthUser {
  id: string;
  email: string;
  displayName: string;
  isPlatformAdmin: boolean;
}

export interface EffectiveTenant {
  id: string;
  name: string;
  code: string;
  logoUrl: string | null;
  schoolType: "sd" | "smp" | "sma" | "smk" | "mixed";
  enabledPhases: string[];
  includeVocationalSubjects: boolean;
}

export interface AuthSession {
  user: AuthUser;
  effectiveTenantId: string | null;
  effectiveTenant: EffectiveTenant | null;
  roles: string[];
  permissions: string[];
}

export interface LoginResponse {
  user: AuthUser;
  csrfToken: string;
}

export async function login(
  email: string,
  password: string
): Promise<ApiResponse<LoginResponse>> {
  const res = await post<LoginResponse>("/api/v1/auth/login", { email, password });
  if (res.data?.csrfToken) {
    setCsrfToken(res.data.csrfToken);
  }
  return res;
}

export async function logout(): Promise<ApiResponse<{ status: string }>> {
  const res = await post<{ status: string }>("/api/v1/auth/logout");
  setCsrfToken(null);
  return res;
}

export async function getMe(): Promise<ApiResponse<AuthSession>> {
  return get<AuthSession>("/api/v1/auth/me");
}
