package programs

// StudentGate is "what can this student reach", split into pieces so a list
// can SHOW a locked item with a reason instead of hiding it.
//
// Splitting is safe because of one equivalence:
//
//	EXISTS(A AND B) ≡ EXISTS(A) AND COALESCE(bool_or(B over A), false)
//
// With no A-row both sides are false; otherwise bool_or is true exactly when
// some A-row satisfies B. So Reachable keeps the semantics every
// open-the-content path already relies on, and the aggregate simultaneously
// gives the rule we want for free: a course/exam may be an item of several
// programs, and open in any one of them means open.
//
// Bind $1 = tenant, $2 = student; a query embedding these must start its own
// parameters at $3. Every alias inside (pi, p, sec, en, prev, pip, bc, be, and
// lc/le from ItemIsLiveConditionFor) is private to the subqueries — callers
// must not reference them, nor reuse them for the outer table.
type StudentGate struct {
	// Enrolled: published content linked to a published program the student is
	// enrolled in. No sequential gate, so a locked item is still Enrolled.
	Enrolled string
	// Unlocked: boolean, safe in a SELECT list.
	Unlocked string
	// BlockedBy: title of the earliest required predecessor still to finish;
	// NULL when the item is not blocked.
	BlockedBy string
	// Reachable: Enrolled AND Unlocked — the ONE gate for "may open this".
	Reachable string
}

// StudentGateFor builds the gate for one content type ("course" / "exam")
// against the given outer table alias.
func StudentGateFor(itemType, alias string) StudentGate {
	// The enrolled-items rowset, shared by all three expressions so the
	// enrolment rule is written once. It cannot be shared by SQL *scope* —
	// pi/en live inside the WHERE's EXISTS and are invisible to the SELECT
	// list — so the string is what gets reused.
	from := `
		FROM program_items pi
		JOIN programs p ON p.id = pi.program_id AND p.status = 'published'
		JOIN program_sections sec ON sec.id = pi.section_id
		JOIN program_enrollments en ON en.program_id = pi.program_id
		WHERE pi.item_type = '` + itemType + `' AND pi.item_id = ` + alias + `.id
		  AND pi.tenant_id = $1
		  AND en.tenant_id = $1 AND en.student_id = $2 AND en.status IN ('active', 'completed')`

	// A predecessor blocks when it is required, earlier, live, and not yet
	// completed on this enrollment. Stated once: the flag asks whether any
	// exists, the reason picks the earliest. Non-live predecessors are skipped
	// — a program may be published with draft items, and an invisible
	// predecessor would otherwise lock the rest of the section forever.
	blocking := `prev.section_id = pi.section_id AND prev.is_required
			  AND prev.sort_order < pi.sort_order
			  AND ` + ItemIsLiveConditionFor("prev") + `
			  AND NOT EXISTS (
				SELECT 1 FROM program_item_progress pip
				WHERE pip.enrollment_id = en.id AND pip.program_item_id = prev.id
				  AND pip.status = 'completed'
			  )`

	// Per (item, program) unlock flag. Never NULL: unlock_mode is NOT NULL and
	// NOT EXISTS never yields NULL.
	open := `(sec.unlock_mode = 'always_open' OR NOT EXISTS (
			SELECT 1 FROM program_items prev WHERE ` + blocking + `))`

	// Per (item, program) reason. A predecessor is a course or an exam, so
	// both titles are joined and coalesced. Aliased bc/be, never c/e — using
	// the outer alias here would rebind pi.item_id to this join and match
	// everything.
	firstBlocker := `(SELECT COALESCE(bc.title, be.title)
			FROM program_items prev
			LEFT JOIN courses bc ON prev.item_type = 'course' AND bc.id = prev.item_id AND bc.tenant_id = $1
			LEFT JOIN exams  be ON prev.item_type = 'exam'   AND be.id = prev.item_id AND be.tenant_id = $1
			WHERE ` + blocking + `
			ORDER BY prev.sort_order
			LIMIT 1)`

	g := StudentGate{
		Enrolled: alias + `.status = 'published' AND EXISTS (SELECT 1 ` + from + `)`,
		Unlocked: `COALESCE((SELECT bool_or(` + open + `) ` + from + `), false)`,
		// Self-guarding: if any enrolled program has it open there is nothing
		// to finish first. min() breaks a multi-program tie alphabetically —
		// arbitrary but deterministic; in practice an item sits in one program.
		BlockedBy: `(SELECT CASE WHEN bool_or(` + open + `) THEN NULL
				 ELSE min(` + firstBlocker + `) END ` + from + `)`,
	}
	g.Reachable = g.Enrolled + ` AND ` + g.Unlocked
	return g
}
