"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { useAuth } from "@/lib/auth-provider";
import { Skeleton } from "@/components/ui/skeleton";

/**
 * Page-level twin of the sidebar's permission filter — the sidebar hides
 * the link, this blocks direct navigation to the URL. Same permission
 * string(s) the backend endpoint actually checks, so the two can't drift.
 * Pass an array when the endpoint accepts any-of (e.g. RequireAnyPermission
 * on the backend).
 */
export function RequirePermission({ permission, children }: { permission: string | string[]; children: React.ReactNode }) {
  const { session, loading } = useAuth();
  const router = useRouter();
  const required = Array.isArray(permission) ? permission : [permission];
  const allowed = required.some((p) => session?.permissions.includes(p)) ?? false;

  useEffect(() => {
    if (!loading && session && !allowed) router.replace("/app");
  }, [loading, session, allowed, router]);

  if (loading || !session || !allowed) {
    return (
      <div className="p-6">
        <Skeleton className="h-8 w-48" />
      </div>
    );
  }
  return <>{children}</>;
}
