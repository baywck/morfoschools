package app

import (
	"context"

	identitymodule "morfoschools/backend/internal/modules/identity"
)

type dbExecer = identitymodule.DBExecer

func archiveUser(ctx context.Context, e dbExecer, userID string) error {
	return identitymodule.ArchiveUser(ctx, e, userID)
}

func restoreUser(ctx context.Context, e dbExecer, userID, overrideEmail string) (string, bool, error) {
	return identitymodule.RestoreUser(ctx, e, userID, overrideEmail)
}

func cascadeArchiveUserIfOrphan(ctx context.Context, e dbExecer, userID string) (bool, error) {
	return identitymodule.CascadeArchiveUserIfOrphan(ctx, e, userID)
}

func archiveAllProfilesForUser(ctx context.Context, e dbExecer, userID string) error {
	return identitymodule.ArchiveAllProfilesForUser(ctx, e, userID)
}

func userIDForProfile(ctx context.Context, e dbExecer, table, profileID string) (string, error) {
	return identitymodule.UserIDForProfile(ctx, e, table, profileID)
}
