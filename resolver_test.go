package dusk_test

import (
	"testing"

	"github.com/reusserdesign/laravel-go-dusk"
)

func TestResolverFormat(t *testing.T) {
	r := dusk.NewElementResolver(nil, "", "")
	r.Prefix = "body"
	r.Elements = map[string]string{"@submit": "button[type=submit]", "@submit-all": "#all"}
	cases := map[string]string{
		"":                   "body",
		"@submit":            "body button[type=submit]",
		"@submit-all":        "body #all",
		"@login-button":      `body [dusk="login-button"]`,
		"@a > @b":            `body [dusk="a"] > [dusk="b"]`,
		"form @submit":       "body form button[type=submit]",
		"input[name=email]":  "body input[name=email]",
		"div:has(@missing)":  "body div:has(@missing)",
		"@foo:not(.visible)": `body [dusk="foo:not(.visible"])`,
	}
	for selector, want := range cases {
		if got := r.Format(selector); got != want {
			t.Errorf("Format(%q) = %q, want %q", selector, got, want)
		}
	}

	custom := dusk.NewElementResolver(nil, "#app", "data-test")
	if got := custom.Format("@save"); got != `#app [data-test="save"]` {
		t.Errorf("custom attribute: %q", got)
	}
}
