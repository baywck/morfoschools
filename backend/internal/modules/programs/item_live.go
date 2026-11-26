package programs

// ItemIsLiveCondition is true when a program item points at content students
// can actually reach — i.e. the underlying course or exam is published.
//
// Programs may be published while some of their items are still draft (a
// semester-long program gets filled in as it runs). A draft item is invisible
// to students, so anything that treats items as obligations has to skip it or
// the student is stuck on work that does not exist:
//
//   - sequential unlock would wait forever on a draft predecessor, locking
//     every later item in that section (see reachableCourseCondition /
//     reachableExamCondition)
//   - enrollment completion would never fire, because a required draft item
//     can never gain passing progress (see RecomputeStudentOutcomes)
//
// Expects the item aliased as `pi` and $1 bound to the tenant. Kept here
// because Programs owns composition and requiredness; Courses and Exams
// import it rather than restating the rule.
const ItemIsLiveCondition = `(
	(pi.item_type = 'course' AND EXISTS (
		SELECT 1 FROM courses lc
		 WHERE lc.id = pi.item_id AND lc.tenant_id = $1 AND lc.status = 'published'))
	OR (pi.item_type = 'exam' AND EXISTS (
		SELECT 1 FROM exams le
		 WHERE le.id = pi.item_id AND le.tenant_id = $1 AND le.status = 'published'))
)`

// ItemIsLiveConditionFor returns ItemIsLiveCondition rebound to a different
// item alias, for queries where `pi` is already taken — the sequential-unlock
// subquery aliases the predecessor as `prev`.
func ItemIsLiveConditionFor(alias string) string {
	return `(
	(` + alias + `.item_type = 'course' AND EXISTS (
		SELECT 1 FROM courses lc
		 WHERE lc.id = ` + alias + `.item_id AND lc.tenant_id = $1 AND lc.status = 'published'))
	OR (` + alias + `.item_type = 'exam' AND EXISTS (
		SELECT 1 FROM exams le
		 WHERE le.id = ` + alias + `.item_id AND le.tenant_id = $1 AND le.status = 'published'))
)`
}
