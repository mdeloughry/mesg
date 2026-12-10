// Package githublogin signs people in with GitHub, the only identity. It
// asks for GitHub's default read-only scopes (read:user, user:email) and
// never more.
package githublogin

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// Redirect sends the visitor to GitHub to approve the login.
func Redirect(r *web.Request) *web.Response {
	return social.Redirect(r, social.GitHub)
}

// Callback finishes the login: it finds the account by GitHub's numeric
// id (never by login or email), creates it on the first visit, mirrors
// the login and name, and signs the user in.
func Callback(r *web.Request) *web.Response {
	profile, err := social.User(r, social.GitHub)
	if errors.Is(err, social.ErrDenied) {
		return web.Redirect("/")
	}
	if err != nil {
		return web.Fail(err)
	}

	user, err := sync(r, profile)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, user, true); err != nil {
		return web.Fail(err)
	}

	return auth.RedirectIntended("/c/test")
}

// sync creates or refreshes the user for a GitHub profile.
func sync(ctx context.Context, profile *social.Profile) (*models.User, error) {
	id, err := strconv.ParseInt(profile.ID, 10, 64)
	if err != nil || id <= 0 || profile.Nickname == "" {
		return nil, fmt.Errorf("unexpected GitHub profile (id %q, login %q)", profile.ID, profile.Nickname)
	}

	user, err := model.Query[models.User]().Where("github_id", "=", id).First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		user = models.User{GitHubID: id, Login: profile.Nickname, Name: profile.Name}
		return &user, model.Create(ctx, &user)
	}
	if err != nil {
		return nil, err
	}

	if user.Login != profile.Nickname || user.Name != profile.Name {
		err := model.Update(ctx, &user, db.Values{"login": profile.Nickname, "name": profile.Name})
		if err != nil {
			return nil, err
		}
	}

	return &user, nil
}

// Logout signs the user out on every device's remember-me cookie.
func Logout(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	return web.Redirect("/")
}
