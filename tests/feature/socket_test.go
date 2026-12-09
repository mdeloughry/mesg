package feature_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/web"

	"app/bootstrap"
	"app/models"
)

// serve runs the whole application on a real listener, because upgrading
// to a WebSocket hijacks the connection and the in-process test client
// can't. A non-nil user is logged in after the web middleware, the same
// way laraveltest's ActingAs does.
func serve(t *testing.T, user *models.User) string {
	t.Helper()

	options := bootstrap.Options()
	options.Env = config.ReadTestingEnv(config.Root()).With(map[string]string{
		"APP_ENV":           "testing",
		"APP_KEY":           crypt.GenerateKey(crypt.AES256CBC),
		"CACHE_STORE":       "memory",
		"OTEL_SDK_DISABLED": "true",
		"SESSION_DRIVER":    "memory",
	})
	if user != nil {
		middleware := options.Middleware
		options.Middleware = func(m *laravel.Middleware, cfg *config.Config) {
			middleware(m, cfg)
			m.Web.Append(web.WrapMiddleware(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					next.ServeHTTP(w, r.WithContext(auth.WithUser(r.Context(), user)))
				})
			}))
		}
	}

	app, err := laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })

	server := httptest.NewServer(app)
	t.Cleanup(server.Close)

	return "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"
}

func dial(t *testing.T, url string, header http.Header) (*websocket.Conn, *http.Response, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	return websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: header})
}

func TestSocketEchoesForSignedInUser(t *testing.T) {
	url := serve(t, &models.User{ID: 1, Name: "octocat"})

	conn, _, err := dial(t, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()

	for _, body := range []string{"hello", "still here"} {
		if err := conn.Write(t.Context(), websocket.MessageText, []byte(body)); err != nil {
			t.Fatal(err)
		}

		var got struct{ From, Body string }
		if err := wsjson.Read(t.Context(), conn, &got); err != nil {
			t.Fatal(err)
		}
		if got.From != "octocat" || got.Body != body {
			t.Fatalf("echo = %+v, want from octocat with body %q", got, body)
		}
	}

	conn.Close(websocket.StatusNormalClosure, "")
}

func TestSocketRefusesGuests(t *testing.T) {
	url := serve(t, nil)

	_, res, err := dial(t, url, nil)
	if err == nil {
		t.Fatal("guest opened a socket")
	}
	if res == nil || res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %v, want 401", res)
	}
}

func TestSocketRefusesOtherOrigins(t *testing.T) {
	url := serve(t, &models.User{ID: 1, Name: "octocat"})

	_, res, err := dial(t, url, http.Header{"Origin": {"https://evil.example"}})
	if err == nil {
		t.Fatal("cross-origin page opened a socket")
	}
	if res == nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %v, want 403", res)
	}
}
