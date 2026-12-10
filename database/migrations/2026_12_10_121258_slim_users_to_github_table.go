package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// GitHub is the only identity, so a user is their GitHub id, login and
// display name. No email or password: store as little as possible. The
// avatar comes from the id, so it isn't stored either.
func slimUsersToGithubTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.DropColumn("email")
		table.DropColumn("email_verified_at")
		table.DropColumn("password")
		table.BigInteger("github_id").Change()
		table.String("login").Length(39).Change()
	})
}
