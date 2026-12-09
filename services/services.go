package services

import (
	"context"
	"errors"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"golang.org/x/crypto/ssh"

	"app/hub"
	"app/models"
	"app/protocol"
)

// Channels are the channels this node hosts. P0 has one.
var Channels = []string{"#test"}

type Services struct {
	// Hubs runs the hosted channels. Tests may replace it.
	Hubs *hub.Hubs
}

func New(env *config.Env, app *laravel.App) Services {
	path := env.String("MESG_NODE_KEY", "")
	if path != "" && !filepath.IsAbs(path) {
		path = filepath.Join(config.Root(), path)
	}
	node, err := hub.NodeKey(path)
	if err != nil {
		err = errors.Join(errors.New("reading MESG_NODE_KEY"), err)
	}

	return Services{
		Hubs: hub.NewHubs(hub.Config{
			Node:  node,
			Guard: &protocol.Guard{Keys: noKeys{}, Nonces: &protocol.MemoryNonces{}},
			Store: models.Messages{},
		}, Channels, err),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

// noKeys approves no key. Browser key enrolment (#6) replaces it.
type noKeys struct{}

func (noKeys) Approved(context.Context, int64, ssh.PublicKey) (bool, error) { return false, nil }
