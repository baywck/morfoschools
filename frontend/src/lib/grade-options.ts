import type { Tenant } from "@/lib/modules-api";
import { tenantEnabledPhases } from "@/lib/tenant-education";

const PHASE_GRADES: Record<string, string[]> = {
  a: ["1", "2"],
  b: ["3", "4"],
  c: ["5", "6"],
  d: ["7", "8", "9"],
  e: ["10"],
  f: ["11", "12"],
};

export function gradeOptionsForPhases(phases: string[]) {
  const seen = new Set<string>();
  const grades: string[] = [];
  for (const phase of phases) {
    for (const grade of PHASE_GRADES[phase.toLowerCase()] || []) {
      if (!seen.has(grade)) {
        seen.add(grade);
        grades.push(grade);
      }
    }
  }
  return grades;
}

export function phaseForGrade(grade: string) {
  for (const [phase, grades] of Object.entries(PHASE_GRADES)) {
    if (grades.includes(grade)) return phase;
  }
  return "";
}

// Ready-to-use SelectField options scoped to the tenant's enabled phases.
// Grade is never free-typed anywhere in the app; always offer these options.
export function gradeSelectOptions(
  tenant?: Pick<Tenant, "schoolType" | "enabledPhases"> | null,
  emptyLabel = "Tanpa kelas",
) {
  return [
    { value: "", label: emptyLabel },
    ...gradeOptionsForPhases(tenantEnabledPhases(tenant)).map((grade) => ({
      value: grade,
      label: `Kelas ${grade} · Fase ${(phaseForGrade(grade) || "?").toUpperCase()}`,
    })),
  ];
}
