package apprise_catalog

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func new_demo(t *testing.T) (Catalog, *fake_source) {
	t.Helper()
	src := &fake_source{services: demo_services()}
	c, err := New(src)
	if err != nil {
		t.Fatal(err)
	}
	return c, src
}

func TestNew_Failures(t *testing.T) {
	cases := []struct {
		name string
		src  Source
	}{
		{"load error", &fake_source{load_err: errors.New("boom")}},
		{"no services", &fake_source{}},
		{"only unusable services", &fake_source{services: []Service{
			{ID: "", Name: "no id", Schemes: []string{"x"}},
			{ID: "x", Name: "no schemes"},
			{ID: "y", Schemes: []string{"y"}, Templates: []string{"no scheme here"}},
			{ID: "z", Schemes: []string{"z"}, Templates: []string{"{schema}://{undefined}"}},
		}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if c, err := New(tc.src); err == nil || c != nil {
				t.Errorf("New = %v, %v; want an error", c, err)
			}
		})
	}
}

func TestNew_DropsBadServicesKeepsGood(t *testing.T) {
	svcs := append(demo_services(),
		Service{ID: "zeta", Name: "Duplicate", Schemes: []string{"zeta"}, Templates: []string{"{schema}://x"}},
		Service{ID: "bad", Name: "Bad", Schemes: []string{"bad"}, Templates: []string{"{schema}://{open"}},
	)
	c, err := New(&fake_source{services: svcs})
	if err != nil {
		t.Fatal(err)
	}
	got := c.Services()
	if len(got) != 2 || got[0].ID != "alpha" || got[1].ID != "zeta" {
		t.Fatalf("services = %+v; want alpha, zeta (sorted, bad and duplicate dropped)", got)
	}
	if _, ok := c.Service("bad"); ok {
		t.Error("bad service found")
	}
	if s, ok := c.Service("zeta"); !ok || s.Name != "Zeta Chat" {
		t.Errorf("duplicate replaced the first: %+v", s)
	}
}

func TestNew_NormalizesFields(t *testing.T) {
	c, _ := new_demo(t)
	zeta, _ := c.Service("zeta")
	if zeta.Fields[0].Name != Scheme_field || zeta.Fields[0].Default != "zeta" {
		t.Errorf("scheme field = %+v", zeta.Fields[0])
	}
	required := map[string]bool{}
	for _, f := range zeta.Fields {
		required[f.Name] = f.Required
	}
	want := map[string]bool{Scheme_field: true, "token": true, "targets": false}
	if !reflect.DeepEqual(required, want) {
		t.Errorf("required = %v, want %v", required, want)
	}
	if f, _ := zeta.Field_named("targets"); f.Delimiter != "/" {
		t.Errorf("list delimiter default = %q", f.Delimiter)
	}
	if _, ok := zeta.Field_named("nope"); ok {
		t.Error("Field_named found a missing field")
	}
	alpha, _ := c.Service("alpha")
	if f, _ := alpha.Field_named(Scheme_field); !reflect.DeepEqual(f.Choices, []string{"alpha", "alphas"}) {
		t.Errorf("scheme choices = %v", f.Choices)
	}
	if f, _ := alpha.Field_named("host"); !f.Required {
		t.Error("host is in every template, so required")
	}
	if f, _ := alpha.Field_named("token"); !f.Required {
		t.Error("token is in every template, so required")
	}
	if f, _ := alpha.Field_named("port"); f.Required {
		t.Error("port is optional")
	}
}

func TestServices_ReturnsCopy(t *testing.T) {
	c, _ := new_demo(t)
	got := c.Services()
	got[0].Name = "changed"
	if c.Services()[0].Name == "changed" {
		t.Error("Services exposes internal state")
	}
	if _, ok := c.Service("missing"); ok {
		t.Error("Service found a missing id")
	}
}

func TestBuild_URL(t *testing.T) {
	cases := []struct {
		name    string
		service string
		in      Input
		url     string
		masked  string
	}{
		{"simple", "zeta", Input{Values: map[string]string{"token": "12:abc"}}, "zeta://12:abc", "zeta://****"},
		{"list joined", "zeta", Input{Values: map[string]string{"token": "12:abc", "targets": "a, b ,\nc,,"}}, "zeta://12:abc/a/b/c", "zeta://****/a/b/c"},
		{"list escapes items", "zeta", Input{Values: map[string]string{"token": "12:abc", "targets": "#room, @me"}}, "zeta://12:abc/%23room/%40me", "zeta://****/%23room/%40me"},
		{"scheme upper case", "alpha", Input{Values: map[string]string{"schema": "ALPHAS", "host": "h", "token": "t"}}, "alphas://h/t", "alphas://h/****"},
		{"full with query", "alpha", Input{Values: map[string]string{"user": "me", "password": "p w", "host": "h", "port": "25", "token": "t", "mode": "fast"}},
			"alpha://me:p%20w@h:25/t?mode=fast", "alpha://me:****@h:25/****?mode=fast"},
		{"extra query", "alpha", Input{Values: map[string]string{"host": "h", "token": "t"}, Query: "?format=markdown&apikey=zzz&"},
			"alpha://h/t?format=markdown&apikey=zzz", "alpha://h/****?format=markdown&apikey=****"},
		{"colon escaped beside colon", "alpha", Input{Values: map[string]string{"user": "a:b", "password": "p", "host": "h", "port": "1", "token": "t", "mode": "slow"}},
			"alpha://a%3Ab:p@h:1/t?mode=slow", "alpha://a%3Ab:****@h:1/****?mode=slow"},
		{"path keeps slash", "alpha", Input{Values: map[string]string{"host": "h", "path": "/api/v1", "token": "t"}}, "alpha://h/api/v1/t", "alpha://h/api/v1/****"},
		{"whitespace trimmed", "zeta", Input{Values: map[string]string{"token": "  12:abc  "}}, "zeta://12:abc", "zeta://****"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := new_demo(t)
			res, err := c.Build_url(tc.service, tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if !res.Ok() || res.URL != tc.url || res.Masked != tc.masked {
				t.Errorf("got ok=%v url=%q masked=%q missing=%v errors=%v\nwant url=%q masked=%q",
					res.Ok(), res.URL, res.Masked, res.Missing, res.Errors, tc.url, tc.masked)
			}
		})
	}
}

func TestBuild_Problems(t *testing.T) {
	cases := []struct {
		name         string
		service      string
		in           Input
		missing      []string
		error_fields []string
		warn_fields  []string
		masked       string
	}{
		{"empty form", "zeta", Input{}, []string{"token"}, nil, nil, "zeta://{token}"},
		{"missing in template", "alpha", Input{Values: map[string]string{"host": "h"}}, []string{"token"}, nil, nil, "alpha://h/{token}"},
		{"bad scheme", "alpha", Input{Values: map[string]string{"schema": "ftp", "host": "h", "token": "t"}}, nil, []string{"schema"}, nil, "alpha://h/****"},
		{"bad int", "alpha", Input{Values: map[string]string{"user": "u", "password": "p", "host": "h", "port": "x", "token": "t", "mode": "fast"}}, nil, []string{"port"}, nil, "alpha://u:****@h:x/****?mode=fast"},
		{"int out of range", "alpha", Input{Values: map[string]string{"user": "u", "password": "p", "host": "h", "port": "70000", "token": "t", "mode": "fast"}}, nil, []string{"port"}, nil, "alpha://u:****@h:70000/****?mode=fast"},
		{"bad choice", "alpha", Input{Values: map[string]string{"user": "u", "password": "p", "host": "h", "port": "1", "token": "t", "mode": "warp"}}, nil, []string{"mode"}, nil, "alpha://u:****@h:1/****?mode=warp"},
		{"partial fields pick the template that can use them", "alpha", Input{Values: map[string]string{"host": "h", "token": "t", "user": "u"}}, []string{"password", "port", "mode"}, nil, nil, "alpha://u:{password}@h:{port}/****?mode={mode}"},
		{"fields that do not combine", "alpha", Input{Values: map[string]string{"host": "h", "token": "t", "path": "/p", "mode": "fast"}}, nil, []string{"mode"}, nil, "alpha://h/p/****"},
		{"pattern is only a warning", "zeta", Input{Values: map[string]string{"token": "nope"}}, nil, nil, []string{"token"}, "zeta://****"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := new_demo(t)
			res, err := c.Build_url(tc.service, tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(res.Missing, tc.missing) {
				t.Errorf("missing = %v, want %v", res.Missing, tc.missing)
			}
			if got := keys_of(res.Errors); !reflect.DeepEqual(got, tc.error_fields) {
				t.Errorf("error fields = %v, want %v (%v)", got, tc.error_fields, res.Errors)
			}
			if got := keys_of(res.Warnings); !reflect.DeepEqual(got, tc.warn_fields) {
				t.Errorf("warning fields = %v, want %v", got, tc.warn_fields)
			}
			if res.Masked != tc.masked {
				t.Errorf("masked = %q, want %q", res.Masked, tc.masked)
			}
			if len(tc.warn_fields) == 0 && res.URL != "" {
				t.Errorf("URL = %q for an unusable form", res.URL)
			}
			if len(tc.warn_fields) > 0 && (!res.Ok() || res.URL == "") {
				t.Error("a warning must not stop the URL")
			}
		})
	}
}

func keys_of(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	if len(out) > 1 {
		for i := range out {
			for j := i + 1; j < len(out); j++ {
				if out[j] < out[i] {
					out[i], out[j] = out[j], out[i]
				}
			}
		}
	}
	return out
}

func TestBuild_UnknownService(t *testing.T) {
	c, _ := new_demo(t)
	if _, err := c.Build_url("nope", Input{}); err == nil {
		t.Error("want an error for an unknown service")
	}
}

func TestBuild_SourceRefusalIsRedacted(t *testing.T) {
	c, src := new_demo(t)
	res, err := c.Build_url("alpha", Input{Values: map[string]string{"host": "refuse", "token": "s3cret"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Ok() || res.URL != "" || res.Errors[""] == "" {
		t.Fatalf("result = %+v", res)
	}
	if strings.Contains(res.Errors[""], "s3cret") || !strings.Contains(res.Errors[""], "****") {
		t.Errorf("refusal leaks the secret: %q", res.Errors[""])
	}
	if len(src.checked) != 1 || !strings.Contains(src.checked[0], "s3cret") {
		t.Errorf("source saw %v", src.checked)
	}
}

func TestParse_URL(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		service string
		values  map[string]string
		query   string
	}{
		{"simple", "zeta://12:abc", "zeta", map[string]string{"schema": "zeta", "token": "12:abc"}, ""},
		{"trailing slash", "zeta://12:abc/", "zeta", map[string]string{"schema": "zeta", "token": "12:abc"}, ""},
		{"scheme case", "ZETA://12:abc/x", "zeta", map[string]string{"schema": "zeta", "token": "12:abc", "targets": "x"}, ""},
		{"list unescaped", "zeta://12:abc/%23a/b", "zeta", map[string]string{"schema": "zeta", "token": "12:abc", "targets": "#a, b"}, ""},
		{"second scheme", "alphas://h/t", "alpha", map[string]string{"schema": "alphas", "host": "h", "token": "t"}, ""},
		{"query token and extra", "alpha://u:p@h:25/t?mode=fast&format=md", "alpha",
			map[string]string{"schema": "alpha", "user": "u", "password": "p", "host": "h", "port": "25", "token": "t", "mode": "fast"}, "format=md"},
		{"unescapes", "alpha://a%3Ab:p%20q@h:1/t", "alpha",
			map[string]string{"schema": "alpha", "user": "a:b", "password": "p q", "host": "h", "port": "1", "token": "t"}, ""},
		{"adjacent tokens", "alpha://h/api/v1/t", "alpha", map[string]string{"schema": "alpha", "host": "h", "path": "/api/v1", "token": "t"}, ""},
		{"surrounding space", "  zeta://12:abc  ", "zeta", map[string]string{"schema": "zeta", "token": "12:abc"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := new_demo(t)
			p, ok := c.Parse_url(tc.raw)
			if !ok {
				t.Fatal("not parsed")
			}
			if p.Service_id != tc.service || !reflect.DeepEqual(p.Input.Values, tc.values) || p.Input.Query != tc.query {
				t.Errorf("got %s %v %q\nwant %s %v %q", p.Service_id, p.Input.Values, p.Input.Query, tc.service, tc.values, tc.query)
			}
		})
	}
}

func TestParse_Rejects(t *testing.T) {
	c, _ := new_demo(t)
	for _, raw := range []string{"", "no scheme", "://x", "unknown://x", "alpha://", "alphas:///"} {
		if p, ok := c.Parse_url(raw); ok {
			t.Errorf("Parse_url(%q) = %+v, want not ok", raw, p)
		}
	}
}

// A URL built from a form parses back to the same form, and building that
// again gives the same URL.
func TestBuild_ParseRoundTrip(t *testing.T) {
	forms := []struct {
		service string
		in      Input
	}{
		{"zeta", Input{Values: map[string]string{"token": "12:abc", "targets": "a, b, #c"}}},
		{"alpha", Input{Values: map[string]string{"host": "h", "token": "t"}}},
		{"alpha", Input{Values: map[string]string{"schema": "alphas", "user": "me@x", "password": "p/w:d", "host": "h", "port": "9", "token": "t", "mode": "slow"}, Query: "a=b"}},
		{"alpha", Input{Values: map[string]string{"host": "h", "path": "/p", "token": "t"}}},
	}
	for _, f := range forms {
		c, _ := new_demo(t)
		res, _ := c.Build_url(f.service, f.in)
		if !res.Ok() {
			t.Fatalf("%v: %+v", f.in, res)
		}
		p, ok := c.Parse_url(res.URL)
		if !ok || p.Service_id != f.service {
			t.Fatalf("Parse_url(%q) = %+v, %v", res.URL, p, ok)
		}
		again, _ := c.Build_url(p.Service_id, p.Input)
		if again.URL != res.URL {
			t.Errorf("round trip changed %q to %q", res.URL, again.URL)
		}
	}
}

func TestValidate_URL(t *testing.T) {
	c, src := new_demo(t)
	cases := []struct {
		raw     string
		want    string
		checked bool
	}{
		{"", "Enter an Apprise URL", false},
		{"   ", "Enter an Apprise URL", false},
		{"just words", "starts with a scheme", false},
		{"zeta://12:abc", "", true},
		{"zeta://refuse-me", "rejected zeta://****", true},
	}
	for _, tc := range cases {
		before := len(src.checked)
		err := c.Validate_url(tc.raw)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("Validate_url(%q) = %v", tc.raw, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("Validate_url(%q) = %v, want %q", tc.raw, err, tc.want)
		}
		if got := len(src.checked) > before; got != tc.checked {
			t.Errorf("Validate_url(%q) asked the source: %v", tc.raw, got)
		}
	}
}

func TestMask_URL(t *testing.T) {
	c, _ := new_demo(t)
	cases := map[string]string{
		"zeta://12:abc/room":                       "zeta://****/room",
		"alpha://u:pw@h:1/tok?mode=fast&secret=zz": "alpha://u:****@h:1/****?mode=fast&secret=****",
		"unknown://abc/def":                        "unknown://…",
		"nonsense":                                 "…",
		"zeta://a/b/c?x=%zz":                       "zeta://****/b/c?x=%zz",
	}
	for raw, want := range cases {
		if got := c.Mask_url(raw); got != want {
			t.Errorf("Mask_url(%q) = %q, want %q", raw, got, want)
		}
	}
	if got := c.Mask_url("alphas://"); got != "alphas://…" {
		t.Errorf("unparsable known scheme = %q", got)
	}
}

func TestTemplate_Parsing(t *testing.T) {
	good, err := parse_template("{schema}://{a}:{b}@{c}{d}/x?k={e}&j={f}")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(good.tokens, []string{"a", "b", "c", "d", "e", "f"}) || !good.follows["d"] || good.follows["c"] {
		t.Errorf("template = %+v", good)
	}
	if !good.colon_next["a"] || !good.colon_next["b"] || good.colon_next["c"] {
		t.Errorf("colon_next = %v", good.colon_next)
	}
	for _, bad := range []string{"x://{a}", "{schema}://{a", "{schema}://{}", "{schema}://{schema}", "{schema}://a?k", "{schema}://a?k=v", "{schema}://a?=" + "{x}"} {
		if _, err := parse_template(bad); err == nil {
			t.Errorf("parse_template(%q) accepted", bad)
		}
	}
}
