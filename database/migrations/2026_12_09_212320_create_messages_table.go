package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Messages are stored exactly as signed and served (see docs/protocol.md),
// so history can be verified byte for byte. A person's messages go with
// their account.
func createMessagesTable(ctx context.Context) error {
	return schema.Create(ctx, "messages", func(table *schema.Blueprint) {
		table.String("channel").Length(200)
		table.BigInteger("seq")
		table.String("msgid").Length(128).Unique()
		table.String("account").Length(39)
		table.BigInteger("uid")
		table.BigInteger("time")
		table.BigInteger("client_time")
		table.Binary("nonce")
		table.String("reply").Length(128)
		table.String("kind").Length(16)
		table.Text("body")
		table.Text("sig")
		table.Text("nsig")

		table.Primary("channel", "seq")
		// Backs up the guard's nonce check, which is in memory and so
		// forgets on restart.
		table.Unique("uid", "nonce")
		table.Foreign("uid").References("users", "github_id").CascadeOnDelete()
	})
}
