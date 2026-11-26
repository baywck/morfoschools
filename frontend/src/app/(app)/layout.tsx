"use client";

import { AuthProvider, useAuth } from "@/lib/auth-provider";
import { ThemeProvider, useTheme } from "@/lib/use-theme";
import { ToastProvider } from "@/components/ui/toast";
import { PromptProvider } from "@/components/ui/prompt-dialog";
import { AppShell } from "@/components/layout/app-shell";
import { Skeleton } from "@/components/ui/skeleton";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import {
  LayoutDashboard,
  Building2,
  Users,
  GraduationCap,
  BookOpen,
  Briefcase,
  CalendarRange,
  FileText,
  ClipboardCheck,
  ClipboardList,
  LibraryBig,
  Settings,
  User,
  Layers,
} from "lucide-react";
import type { NavItem } from "@/components/layout/sidebar";

function AuthGuard({ children }: { children: React.ReactNode }) {
  const { session, loading } = useAuth();
  const router = useRouter();

  useEffect(() => {
    if (!loading && !session) {
      router.replace("/login");
    }
  }, [loading, session, router]);

  if (loading) {
    return (
      <div className="flex h-screen items-center justify-center bg-[var(--shell)]">
        <div className="flex flex-col items-center gap-3">
          <Skeleton className="h-10 w-10 rounded-full" />
          <Skeleton className="h-4 w-32" />
        </div>
      </div>
    );
  }

  if (!session) return null;
  return <>{children}</>;
}

function TenantBrandLogo() {
  const { session } = useAuth();
  const { dark } = useTheme();
  const tenant = session?.effectiveTenant;
  const logoUrl = tenant?.logoUrl;
  const fallbackLogo = dark ? "/dark.webp" : "/light.webp";

  if (!logoUrl) {
    return <img src={fallbackLogo} alt="Morfoschools" className="h-7 w-7" />;
  }

  return (
    <span className="flex h-9 w-9 items-center justify-center overflow-hidden p-1 ">
      <img
        src={logoUrl}
        alt={tenant?.name ? `${tenant.name} logo` : "Tenant logo"}
        className="h-full w-full object-contain"
        onError={(event) => {
          event.currentTarget.src = fallbackLogo;
          event.currentTarget.className = "h-7 w-7 object-contain";
        }}
      />
    </span>
  );
}

function AppLayoutInner({ children }: { children: React.ReactNode }) {
  const { session } = useAuth();
  const tenantLogoUrl = session?.effectiveTenant?.logoUrl;

  // Favicon follows the tenant logo, same as the header brand mark.
  // Falls back to the Morfosis mark when the tenant has none.
  useEffect(() => {
    const favicon = document.querySelector('link[rel="icon"]') as HTMLLinkElement | null;
    if (favicon) {
      favicon.href = tenantLogoUrl || "/light.webp";
    }
  }, [tenantLogoUrl]);

  // Students get a learning-only sidebar; anyone with a staff-side role
  // keeps the full admin nav. Backend permissions are the real gate —
  // this only trims what the sidebar shows.
  const isStudent = session?.roles.includes("student") ?? false;
  const isStaffish =
    session?.roles.some((r) =>
      ["master_admin", "platform_admin", "school_admin", "academic_admin", "teacher", "staff"].includes(r),
    ) ?? false;
  const studentOnly = isStudent && !isStaffish;

  // Admin/Teachers/Students/Staff all read from the same users list
  // endpoint, gated by users:read — teachers and other non-admin staff
  // roles don't hold it, so those items must not appear for them.
  const can = (permission: string) => session?.permissions.includes(permission) ?? false;

  const navigation: NavItem[] = [
    { label: "Dashboard", href: "/app", icon: LayoutDashboard },
    ...(isStudent && session?.effectiveTenantId
      ? [
          { label: "Kursus Saya", href: "/app/learn", icon: BookOpen },
          { label: "Ujian Saya", href: "/app/ujian", icon: ClipboardCheck },
        ]
      : []),
    ...(session?.roles.includes("master_admin")
      ? [{ label: "Tenants", href: "/app/tenants", icon: Building2 }]
      : []),
    ...(session?.effectiveTenantId && !studentOnly
      ? [
          { label: "Academic", href: "/app/academic", icon: CalendarRange },
          { label: "Subjects", href: "/app/subjects", icon: BookOpen },
          ...(can("users:read") ? [{ label: "Admin", href: "/app/admin", icon: Users }] : []),
          ...(can("users:read") ? [{ label: "Teachers", href: "/app/teachers", icon: GraduationCap }] : []),
          { label: "Classes", href: "/app/classes", icon: Users },
          ...(can("users:read") || can("students:read") ? [{ label: "Students", href: "/app/students", icon: User }] : []),
          ...(can("users:read") ? [{ label: "Staff", href: "/app/staff", icon: Briefcase }] : []),
          { label: "Programs", href: "/app/programs", icon: Layers },
          { label: "Courses", href: "/app/courses", icon: FileText },
          { label: "Exams", href: "/app/exams", icon: ClipboardCheck },
          { label: "Blueprints", href: "/app/blueprints", icon: ClipboardList },
          { label: "Master CP", href: "/app/curriculum-cp", icon: LibraryBig },
          // Stimuli library hidden from sidebar (Opsi B). Stimuli
          // are inline by default — each one bound to its group via
          // exam_question_groups snapshots. Power users can still
          // hit /app/stimuli directly to manage shared library, but
          // 90% of authoring happens inline so we don't promote it.
        ]
      : []),
    { label: "Profile Settings", href: "/app/settings", icon: Settings },
  ];

  return (
    <AuthGuard>
      <AppShell navigation={navigation} brand={<TenantBrandLogo />}>
        {children}
      </AppShell>
    </AuthGuard>
  );
}

export default function AppLayout({ children }: { children: React.ReactNode }) {
  return (
    <ThemeProvider>
      <AuthProvider>
        <ToastProvider>
          <PromptProvider>
            <AppLayoutInner>{children}</AppLayoutInner>
          </PromptProvider>
        </ToastProvider>
      </AuthProvider>
    </ThemeProvider>
  );
}
