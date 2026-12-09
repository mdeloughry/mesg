// Package channel serves a channel's page and its history.
package channel

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/services"
)

// name turns the path's {channel} into a hosted channel name, or "".
func name(r *web.Request) string {
	channel := "#" + r.PathValue("channel")
	if !slices.Contains(services.Channels, channel) {
		return ""
	}

	return channel
}

// Show is the chat page. The page itself connects to the socket.
func Show(r *web.Request) *web.Response {
	channel := name(r)
	if channel == "" {
		return web.Abort(http.StatusNotFound)
	}

	return inertia.Render("channel/Show", inertia.Props{"channel": channel})
}

// History serves every message in the channel as JSON Lines, in seq
// order, for cmd/mesg-verify.
func History(r *web.Request) *web.Response {
	channel := name(r)
	if channel == "" {
		return web.Abort(http.StatusNotFound)
	}
	hubs := services.From(r).Hubs
	store, err := hubs.Store()
	if err != nil {
		return web.Fail(err)
	}

	var out bytes.Buffer
	for after := int64(0); ; {
		page, err := store.After(r, channel, after, 1000)
		if err != nil {
			return web.Fail(err)
		}
		for _, m := range page {
			line, err := json.Marshal(m)
			if err != nil {
				return web.Fail(err)
			}
			out.Write(append(line, '\n'))
			after = m.Seq
		}
		if len(page) < 1000 {
			break
		}
	}

	return web.Text(out.String()).WithHeader("Content-Type", "application/jsonl; charset=utf-8")
}
