package feature_test

import (
	"regexp"
	"strings"
	"testing"

	"app/tests"
)

var (
	scriptTag = regexp.MustCompile(`<script\b[^>]*>`)
	nonceAttr = regexp.MustCompile(`nonce="([^"]+)"`)
	nonceSrc  = regexp.MustCompile(`'nonce-([^']+)'`)
)

func TestPagesSendAStrictContentSecurityPolicy(t *testing.T) {
	client := tests.New(t)

	res := client.Get("/").AssertOK()
	policy := res.Header.Get("Content-Security-Policy")
	if policy == "" {
		t.Fatal("no Content-Security-Policy header")
	}

	for _, banned := range []string{"'unsafe-inline'", "'unsafe-eval'", "*", "http:"} {
		if strings.Contains(policy, banned) {
			t.Errorf("policy allows %s: %s", banned, policy)
		}
	}
	for _, want := range []string{"script-src 'nonce-", "'strict-dynamic'", "object-src 'none'", "base-uri 'none'", "frame-ancestors 'none'"} {
		if !strings.Contains(policy, want) {
			t.Errorf("policy is missing %s: %s", want, policy)
		}
	}

	match := nonceSrc.FindStringSubmatch(policy)
	if match == nil {
		t.Fatalf("no nonce in policy: %s", policy)
	}
	nonce := match[1]

	// Every executable script must carry this response's nonce. Inertia's
	// page data is JSON, which the browser never runs.
	for _, tag := range scriptTag.FindAllString(res.Body, -1) {
		if strings.Contains(tag, `type="application/json"`) {
			continue
		}
		got := nonceAttr.FindStringSubmatch(tag)
		if got == nil || got[1] != nonce {
			t.Errorf("script without the response's nonce: %s", tag)
		}
	}

	again := nonceSrc.FindStringSubmatch(client.Get("/").Header.Get("Content-Security-Policy"))
	if again == nil || again[1] == nonce {
		t.Error("nonce was reused across requests")
	}
}

func TestPagesLoadNoThirdPartyAssets(t *testing.T) {
	body := tests.New(t).Get("/").AssertOK().Body

	for _, tag := range regexp.MustCompile(`<(script|link)\b[^>]*>`).FindAllString(body, -1) {
		if strings.Contains(tag, "https://") || strings.Contains(tag, "http://") || strings.Contains(tag, `src="//`) || strings.Contains(tag, `href="//`) {
			t.Errorf("third-party asset: %s", tag)
		}
	}
}
