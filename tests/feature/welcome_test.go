package feature_test

import (
	"testing"

	"app/tests"
)

func TestTheWelcomePageRendersForGuests(t *testing.T) {
	tests.New(t).Get("/").AssertOK().AssertInertia("Welcome").AssertProp("user", nil)
}
