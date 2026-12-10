package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/auth/social"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func github(id, login, name string) *social.Profile {
	return &social.Profile{ID: id, Nickname: login, Name: name, Email: login + "@example.com", EmailVerified: true}
}

func TestSigningInWithGitHubCreatesTheAccount(t *testing.T) {
	client := tests.New(t)
	gh := client.FakeSocial(social.GitHub, github("583231", "octocat", "The Octocat"))

	gh.Get("/auth/github/redirect").AssertRedirect("https://social.fake/github/authorize")
	gh.Get("/auth/github/callback").AssertRedirect("/c/test")

	client.Get("/c/test").AssertOK()
	client.AssertDatabaseHas("users", db.Values{"github_id": 583231, "login": "octocat", "name": "The Octocat"})
}

func TestAccountsAreMatchedByGitHubIDNotLogin(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.User, func(u *models.User) { u.GitHubID, u.Login = 583231, "octocat" })
	// Someone else now holds the old login: they must not get this account.
	client.FakeSocial(social.GitHub, github("777", "octocat", "Imposter")).Get("/auth/github/callback")
	client.Post("/logout", nil)
	// The original user renamed themselves on GitHub.
	client.FakeSocial(social.GitHub, github("583231", "octo-renamed", "The Octocat")).Get("/auth/github/callback")

	client.AssertDatabaseHas("users", db.Values{"github_id": 583231, "login": "octo-renamed"})
	client.AssertDatabaseHas("users", db.Values{"github_id": 777, "login": "octocat", "name": "Imposter"})
	client.AssertDatabaseCount("users", 2)
}

func TestLoginAsksOnlyForReadOnlyScopes(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"GITHUB_CLIENT_ID":     "test-client",
		"GITHUB_CLIENT_SECRET": "test-secret",
	}))
	location := client.Get("/auth/github/redirect").Header.Get("Location")
	parsed, err := url.Parse(location)
	if err != nil || parsed.Host != "github.com" {
		t.Fatalf("redirect = %q", location)
	}
	if scope := parsed.Query().Get("scope"); scope != "read:user user:email" {
		t.Errorf("scope = %q, want only read:user user:email", scope)
	}
}

func TestGuestsAreSentToGitHub(t *testing.T) {
	client := tests.New(t)
	client.Get("/c/test").AssertRedirect("/auth/github/redirect")
}

func TestCancellingOnGitHubGoesHome(t *testing.T) {
	client := tests.New(t)
	client.FakeSocialDenied(social.GitHub).Get("/auth/github/callback").AssertRedirect("/")
	client.AssertDatabaseCount("users", 0)
}

func TestSigningOut(t *testing.T) {
	client := tests.New(t)
	client.FakeSocial(social.GitHub, github("1", "octocat", "")).Get("/auth/github/callback")
	client.Get("/c/test").AssertOK()

	client.Post("/logout", nil).AssertRedirect("/")
	if status := client.Get("/c/test").Status; status == 200 {
		t.Error("still signed in after logging out")
	}
}

func TestHomeShowsWhoIsSignedIn(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User, func(u *models.User) { u.GitHubID, u.Login = 42, "octocat" })

	body := client.ActingAs(&user).Get("/").AssertOK().Body
	if !strings.Contains(body, "avatars.githubusercontent.com/u/42") {
		t.Error("home page doesn't carry the user's avatar")
	}
}
