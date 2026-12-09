// Package node describes this home node to anyone who asks.
package node

import (
	"go.laravel.com/web"
	"golang.org/x/crypto/ssh"

	"app/services"
)

// Key serves the node's public key as an authorized_keys line: the key
// mesg-verify needs to check this node's nsig signatures.
func Key(r *web.Request) *web.Response {
	key, err := services.From(r).Hubs.NodeKey()
	if err != nil {
		return web.Fail(err)
	}

	return web.Text(string(ssh.MarshalAuthorizedKey(key)))
}
