package collaboration

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

type collabResult int64

func (r collabResult) LastInsertId() (int64, error) { return 0, nil }
func (r collabResult) RowsAffected() (int64, error) { return int64(r), nil }

type recordingCollabDB struct {
	query string
	args  []any
}

func (db *recordingCollabDB) ExecContext(_ context.Context, query string, args ...any) (sql.Result, error) {
	db.query = query
	db.args = args
	return collabResult(0), nil
}

type panicCollabDB struct{}

func (panicCollabDB) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	panic("db should not be called for invalid resource spec")
}
func (panicCollabDB) QueryRowContext(context.Context, string, ...any) *sql.Row {
	panic("db should not be called for invalid resource spec")
}
func (panicCollabDB) QueryContext(context.Context, string, ...any) (*sql.Rows, error) {
	panic("db should not be called for invalid resource spec")
}
func (panicCollabDB) BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error) {
	panic("db should not be called for invalid resource spec")
}

func TestResourceSpecRejectsUnknownTablesBeforeSQL(t *testing.T) {
	ctx := context.Background()
	db := panicCollabDB{}
	bad := ResourceSpec{ParentTable: "exams; DROP TABLE users; --", CollabTable: "exam_collaborators", ParentFKColumn: "exam_id"}

	if err := UpdateCollaboratorRole(ctx, db, bad, "tenant", "collab", "viewer"); err == nil {
		t.Fatal("UpdateCollaboratorRole accepted invalid resource spec")
	}
	if _, err := LoadCollaboratorUserID(ctx, db, bad, "tenant", "collab"); err == nil {
		t.Fatal("LoadCollaboratorUserID accepted invalid resource spec")
	}
	if _, err := RemoveCollaborator(ctx, db, bad, "tenant", "collab"); err == nil {
		t.Fatal("RemoveCollaborator accepted invalid resource spec")
	}
	if _, _, err := TransferOwnership(ctx, db, bad, TransferOwnershipInput{TenantID: "tenant", ParentID: "parent", NewOwnerID: "new", ActorUserID: "actor"}); err == nil {
		t.Fatal("TransferOwnership accepted invalid resource spec")
	}
	if _, err := LoadOwnerID(ctx, db, bad, "tenant", "parent"); err == nil {
		t.Fatal("LoadOwnerID accepted invalid resource spec")
	}
	if _, err := InviteCollaborator(ctx, db, bad, InviteCollaboratorInput{TenantID: "tenant", ParentID: "parent", UserID: "user", Role: "viewer", InvitedBy: "actor"}); err == nil {
		t.Fatal("InviteCollaborator accepted invalid resource spec")
	}
	if _, _, err := ResolveCollaboratorParent(ctx, db, bad, "collab"); err == nil {
		t.Fatal("ResolveCollaboratorParent accepted invalid resource spec")
	}
	if _, err := ListCollaborators(ctx, db, bad, "tenant", "parent"); err == nil {
		t.Fatal("ListCollaborators accepted invalid resource spec")
	}
}

func TestCollaboratorMutationsIncludeTenantPredicate(t *testing.T) {
	ctx := context.Background()
	spec := ResourceSpec{ParentTable: "exams", CollabTable: "exam_collaborators", ParentFKColumn: "exam_id"}
	db := &recordingCollabDB{}

	if err := UpdateCollaboratorRole(ctx, db, spec, "tenant-1", "collab-1", "viewer"); err != nil {
		t.Fatalf("UpdateCollaboratorRole error: %v", err)
	}
	if !strings.Contains(db.query, "tenant_id = $3") || len(db.args) != 3 || db.args[2] != "tenant-1" {
		t.Fatalf("expected tenant predicate in update, query=%q args=%#v", db.query, db.args)
	}

	if _, err := RemoveCollaborator(ctx, db, spec, "tenant-2", "collab-1"); err != nil {
		t.Fatalf("RemoveCollaborator error: %v", err)
	}
	if !strings.Contains(db.query, "tenant_id = $2") || len(db.args) != 2 || db.args[1] != "tenant-2" {
		t.Fatalf("expected tenant predicate in delete, query=%q args=%#v", db.query, db.args)
	}
}

func TestResourceSpecAllowsKnownResources(t *testing.T) {
	valid := []ResourceSpec{
		{ParentTable: "exams", CollabTable: "exam_collaborators", ParentFKColumn: "exam_id"},
		{ParentTable: "courses", CollabTable: "course_collaborators", ParentFKColumn: "course_id"},
		{ParentTable: "blueprint_templates", CollabTable: "blueprint_template_collaborators", ParentFKColumn: "template_id"},
	}
	for _, spec := range valid {
		if err := spec.validate(); err != nil {
			t.Fatalf("expected valid spec %#v: %v", spec, err)
		}
	}
}
