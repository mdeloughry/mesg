package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
)

// User is a GitHub account that has signed in. GitHubID is the identity;
// Login and Name are mirrored from GitHub on every sign-in.
type User struct {
	ID            int64     `json:"id"`
	GitHubID      int64     `json:"github_id" db:"github_id"`
	Login         string    `json:"login"`
	Name          string    `json:"name"`
	RememberToken *string   `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (u User) AuthIdentifier() string {
	return strconv.FormatInt(u.ID, 10)
}

// AuthPassword is always empty: nobody has a password.
func (u User) AuthPassword() string {
	return ""
}

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}

	return *u.RememberToken
}

// Avatar is the user's GitHub picture, which GitHub serves by id.
func (u User) Avatar() string {
	return "https://avatars.githubusercontent.com/u/" + strconv.FormatInt(u.GitHubID, 10) + "?v=4"
}

func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
