"use client";

import { Mail, ShieldCheck, User } from "lucide-react";
import { PageShell } from "@/components/layout/page-shell";
import { useAuth } from "@/lib/auth-provider";

// Placeholder profile view: displays session data already loaded on login.
// No edit form yet — there is no backend endpoint for updating a user's own
// profile (name/password) to wire it to.
export default function AccountPage() {
  const { session } = useAuth();

  return (
    <PageShell title="Akun Saya" subtitle="Detail akun yang sedang login.">
      <div className="mx-auto max-w-lg space-y-4 p-4">
        <div className="flex items-center gap-3 rounded-xl border border-[var(--border)] bg-[var(--card)] p-4">
          <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-[var(--brand-soft)] text-[14px] font-bold text-[var(--brand-strong)]">
            {session?.user.displayName?.charAt(0) || "?"}
          </div>
          <div className="min-w-0">
            <p className="truncate text-[14px] font-semibold text-[var(--foreground)]">
              {session?.user.displayName}
            </p>
            <p className="truncate text-[12px] text-[var(--muted-foreground)]">
              {session?.effectiveTenant?.name || "Platform"}
            </p>
          </div>
        </div>

        <div className="divide-y divide-[var(--border)] rounded-xl border border-[var(--border)] bg-[var(--card)]">
          <div className="flex items-center gap-3 px-4 py-3">
            <Mail size={15} className="shrink-0 text-[var(--muted-foreground)]" />
            <div className="min-w-0">
              <p className="text-[10px] uppercase tracking-wide text-[var(--muted-foreground)]">Email</p>
              <p className="truncate text-[12.5px] text-[var(--foreground)]">{session?.user.email}</p>
            </div>
          </div>
          <div className="flex items-center gap-3 px-4 py-3">
            <ShieldCheck size={15} className="shrink-0 text-[var(--muted-foreground)]" />
            <div className="min-w-0">
              <p className="text-[10px] uppercase tracking-wide text-[var(--muted-foreground)]">Peran</p>
              <p className="truncate text-[12.5px] capitalize text-[var(--foreground)]">
                {session?.roles?.join(", ").replace(/_/g, " ") || "-"}
              </p>
            </div>
          </div>
          <div className="flex items-center gap-3 px-4 py-3">
            <User size={15} className="shrink-0 text-[var(--muted-foreground)]" />
            <div className="min-w-0">
              <p className="text-[10px] uppercase tracking-wide text-[var(--muted-foreground)]">User ID</p>
              <p className="truncate text-[12.5px] text-[var(--foreground)]">{session?.user.id}</p>
            </div>
          </div>
        </div>

        <p className="text-center text-[11px] text-[var(--muted-foreground)]">
          Edit profil dan ganti kata sandi belum tersedia.
        </p>
      </div>
    </PageShell>
  );
}
