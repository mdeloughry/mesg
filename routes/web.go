package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/channel"
	"app/handlers/githublogin"
	"app/handlers/node"
	"app/handlers/socket"
	"app/handlers/spike"
	"app/handlers/welcome"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", welcome.Show)
	route.Get("/.well-known/mesg-node", node.Key)

	// Guests sent to "login" go straight to GitHub.
	guests := route.Middleware(auth.RedirectIfAuthenticated{})
	guests.Get("/auth/github/redirect", githublogin.Redirect).Name("login")
	guests.Get("/auth/github/callback", githublogin.Callback)
	route.Post("/logout", githublogin.Logout)

	signedIn := route.Middleware(auth.Authenticate{})
	signedIn.Get("/c/{channel}", channel.Show)
	signedIn.Get("/c/{channel}/history", channel.History)
	route.Handle("GET /ws", http.HandlerFunc(socket.Serve)).Timeout(0)

	// TEMPORARY: browser signer check for #2, local only.
	if cfg.App.Env == config.Local {
		route.Get("/_spike/signer", spike.Show)
		route.Handle("POST /_spike/signer", http.HandlerFunc(spike.Verify))
	}

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
