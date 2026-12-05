package apprise_catalog

import (
	"strings"
	"testing"
)

// A URL with user:password in the authority must never show the password,
// whatever template matches (#192), and a lone userinfo is treated as a
// secret: a template can mistake "user:password" for one non-secret token,
// or a service may not mark its userinfo field secret at all.
func TestMask_URLUserinfoIsMasked(t *testing.T) {
	c, _ := new_demo(t)
	cases := map[string]string{
		"alpha://bob:hunter2@host.example:9944/tok": "alpha://bob:****@host.example:9944/****",
		// alpha has no userinfo template without a port, so these cannot be
		// expressed and the preview hides everything but the scheme.
		"alpha://bob:hunter2@host.example/tok": "alpha://…",
		"alpha://bob@host.example/tok":         "alpha://…",
		"zeta://12:abc/room":                   "zeta://****/room",
	}
	for raw, want := range cases {
		if got := c.Mask_url(raw); got != want {
			t.Errorf("Mask_url(%q) = %q, want %q", raw, got, want)
		}
	}
}

// A template whose userinfo token is not marked secret must still not show
// the userinfo of a pasted URL.
func TestMask_URLLoneUserinfoSecretWithoutSecretField(t *testing.T) {
	src := &fake_source{services: []Service{{
		ID: "ntfyl", Name: "NtfyLike", Schemes: []string{"ntfyl"},
		Templates: []string{"{schema}://{user}@{host}/{targets}", "{schema}://{user}:{password}@{host}/{targets}"},
		Fields: []Field{
			{Name: "user", Label: "Username", Type: Type_text},
			{Name: "password", Label: "Password", Type: Type_text, Secret: true},
			{Name: "host", Label: "Host", Type: Type_text},
			{Name: "targets", Label: "Targets", Type: Type_list},
		},
	}}}
	c, err := New(src)
	if err != nil {
		t.Fatal(err)
	}
	got := c.Mask_url("ntfyl://tk_secrettoken@ntfy.example/topic")
	if got != "ntfyl://****@ntfy.example/topic" {
		t.Errorf("Mask_url = %q, want the userinfo hidden", got)
	}
	// With a password template, the same URL parses into both fields.
	p, ok := c.Parse_url("ntfyl://bob:hunter2@ntfy.example/topic")
	if !ok {
		t.Fatal("user:password URL did not parse")
	}
	if p.Input.Values["user"] != "bob" || p.Input.Values["password"] != "hunter2" {
		t.Errorf("parse = %+v, want user and password split", p.Input.Values)
	}
}

// Build_url's preview obeys the same rule when the form holds a
// user:password-shaped value in a field the template shows unmasked.
func TestBuild_URLMaskedPreviewHidesUserinfoPassword(t *testing.T) {
	c, _ := new_demo(t)
	res, err := c.Build_url("alpha", Input{Values: map[string]string{
		"user": "bob", "password": "hunter2", "host": "host.example", "token": "tok",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Ok() {
		t.Fatalf("unexpectedly complete without port and mode: %+v", res)
	}
	if res.Masked != "alpha://bob:****@host.example:{port}/****?mode={mode}" {
		t.Errorf("masked = %q", res.Masked)
	}
	if strings.Contains(res.Masked, "hunter2") {
		t.Errorf("masked %q shows the password", res.Masked)
	}
}
