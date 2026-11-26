"use client";

import Link from "next/link";
import { Suspense } from "react";
import { useSearchParams } from "next/navigation";
import { ExamRunner } from "@/components/exams/student/exam-runner";
import { Skeleton } from "@/components/ui/skeleton";

/**
 * Runner memakai layout penuh sendiri, di luar PageShell: sidebar dan topbar
 * aplikasi adalah jalan keluar yang tidak boleh ada saat ujian berjalan.
 */
export default function ExamRunnerPage() {
  return (
    <Suspense fallback={<Skeleton className="h-screen w-full" />}>
      <RunnerEntry />
    </Suspense>
  );
}

function RunnerEntry() {
  const attemptId = useSearchParams().get("attempt");

  if (!attemptId) {
    return (
      <div className="flex min-h-[60vh] flex-col items-center justify-center gap-2 p-6 text-center">
        <p className="text-[13px] font-semibold text-[var(--foreground)]">Sesi ujian tidak ditemukan</p>
        <Link href="/app/ujian" className="text-[12px] font-medium text-[var(--brand)] hover:underline">
          Kembali ke daftar ujian
        </Link>
      </div>
    );
  }
  return <ExamRunner attemptId={attemptId} />;
}
