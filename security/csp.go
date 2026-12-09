// Package security holds mesg's security middleware.
package security

import (
	"crypto/rand"
	"strings"

	"go.laravel.com/vite"
	"go.laravel.com/web"
)

// ContentSecurityPolicy gives each request a fresh nonce and lets the page
// run only scripts that carry it. Injected script could otherwise call the
// browser's signing key and post as the user, so this is part of the
// signing design, not an extra.
type ContentSecurityPolicy struct {
	// Dev allows the Vite dev server on localhost. Never set it outside
	// APP_ENV=local.
	Dev bool
}

func (p ContentSecurityPolicy) Handle(r *web.Request, next web.Next) *web.Response {
	nonce := rand.Text()
	res := next(r.WithContext(vite.WithCSPNonce(r.Context(), nonce)))

	if res.Header.Get("Content-Security-Policy") == "" {
		res.Header.Set("Content-Security-Policy", p.policy(nonce))
	}

	return res
}

func (p ContentSecurityPolicy) policy(nonce string) string {
	directives := [][]string{
		{"default-src", "'self'"},
		// 'strict-dynamic' lets the nonced entry point load its own imports.
		{"script-src", "'nonce-" + nonce + "'", "'strict-dynamic'"},
		{"style-src", "'self'", "'nonce-" + nonce + "'"},
		{"img-src", "'self'", "data:", "https://avatars.githubusercontent.com"},
		{"font-src", "'self'"},
		{"connect-src", "'self'"},
		// Chrome applies form-action to redirects, and signing in with
		// GitHub redirects there.
		{"form-action", "'self'", "https://github.com"},
		{"frame-ancestors", "'none'"},
		{"base-uri", "'none'"},
		{"object-src", "'none'"},
	}

	if p.Dev {
		vite := "http://localhost:*"
		for i, d := range directives {
			switch d[0] {
			case "style-src":
				// Vite's dev server injects CSS as <style> tags. Browsers
				// ignore 'unsafe-inline' when a nonce is present, so drop it.
				directives[i] = []string{"style-src", "'self'", vite, "'unsafe-inline'"}
			case "img-src", "font-src":
				directives[i] = append(d, vite)
			case "connect-src":
				directives[i] = append(d, vite, "ws://localhost:*")
			}
		}
	}

	parts := make([]string, len(directives))
	for i, d := range directives {
		parts[i] = strings.Join(d, " ")
	}

	return strings.Join(parts, "; ")
}
