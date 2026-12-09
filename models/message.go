package models

import (
	"context"

	"go.laravel.com/db"

	"app/protocol"
)

// message is a row of the messages table.
type message struct {
	Channel    string `db:"channel"`
	Seq        int64  `db:"seq"`
	MsgID      string `db:"msgid"`
	Account    string `db:"account"`
	UID        int64  `db:"uid"`
	Time       int64  `db:"time"`
	ClientTime int64  `db:"client_time"`
	Nonce      []byte `db:"nonce"`
	Reply      string `db:"reply"`
	Kind       string `db:"kind"`
	Body       string `db:"body"`
	Sig        string `db:"sig"`
	NSig       string `db:"nsig"`
}

func (m message) protocol() protocol.Message {
	return protocol.Message{
		V: protocol.Version, MsgID: m.MsgID, Channel: m.Channel, Account: m.Account,
		UID: m.UID, Time: m.Time, ClientTime: m.ClientTime, Nonce: m.Nonce,
		Reply: m.Reply, Kind: protocol.Kind(m.Kind), Body: m.Body, Sig: m.Sig,
		Seq: m.Seq, NSig: m.NSig,
	}
}

// Messages is the hub's Postgres store.
type Messages struct{}

func (Messages) Head(ctx context.Context, channel string) (int64, int64, error) {
	rows, err := db.Table("messages").WhereEq("channel", channel).OrderByDesc("seq").Limit(1).Get[message](db.Writer(ctx))
	if err != nil || len(rows) == 0 {
		return 0, 0, err
	}

	return rows[0].Seq, rows[0].Time, nil
}

func (Messages) Append(ctx context.Context, m protocol.Message) error {
	return db.Table("messages").Insert(ctx, db.Values{
		"channel": m.Channel, "seq": m.Seq, "msgid": m.MsgID, "account": m.Account,
		"uid": m.UID, "time": m.Time, "client_time": m.ClientTime, "nonce": []byte(m.Nonce),
		"reply": m.Reply, "kind": string(m.Kind), "body": m.Body, "sig": m.Sig, "nsig": m.NSig,
	})
}

func (Messages) After(ctx context.Context, channel string, seq int64, limit int) ([]protocol.Message, error) {
	rows, err := db.Table("messages").WhereEq("channel", channel).WhereGt("seq", seq).OrderBy("seq").Limit(limit).Get[message](ctx)

	return convert(rows, false), err
}

func (Messages) Latest(ctx context.Context, channel string, limit int) ([]protocol.Message, error) {
	rows, err := db.Table("messages").WhereEq("channel", channel).OrderByDesc("seq").Limit(limit).Get[message](ctx)

	return convert(rows, true), err
}

func convert(rows []message, reverse bool) []protocol.Message {
	out := make([]protocol.Message, len(rows))
	for i, row := range rows {
		if reverse {
			out[len(rows)-1-i] = row.protocol()
		} else {
			out[i] = row.protocol()
		}
	}

	return out
}
