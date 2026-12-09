package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Accounts are matched by GitHub's numeric id, never by login: logins can
// be renamed and then claimed by someone else. Login (#4) fills both.
func addGithubToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.BigInteger("github_id").Nullable().Unique()
		table.String("login").Length(39).Nullable()
	})
}
