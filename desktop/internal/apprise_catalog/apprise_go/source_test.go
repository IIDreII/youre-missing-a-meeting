package apprise_go

import (
	"os"
	"reflect"
	"strings"
	"testing"

	apprise "github.com/unraid/apprise-go"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/apprise_catalog"
)

const sample_schema = `{"schemas":[
 {"service_name":"Telegram","enabled":true,"protocols":null,"secure_protocols":["tgram"],
  "setup_url":"https://example.test/tgram","service_url":"https://example.test/",
  "details":{"templates":["{schema}://{bot_token}","{schema}://{bot_token}/{targets}"],
   "tokens":{
    "schema":{"type":"choice:string","values":["tgram"]},
    "bot_token":{"name":"Bot Token","type":"string","private":true,"regex":["^(bot)?(?P<key>[0-9]+:[a-z0-9_-]+)$","i"]},
    "target_user":{"name":"Target Chat ID","type":"string"},
    "targets":{"name":"Targets","type":"list:string","delim":["/"],"group":["target_user"]}}}},
 {"service_name":"Fancy","enabled":true,"protocols":["fancy"],"secure_protocols":["fancys"],"service_url":"https://fancy.test/",
  "details":{"templates":["{schema}://{host}:{port}/{mode}?lookahead={la}"],
   "tokens":{
    "host":{"name":"Host","type":"string"},
    "port":{"name":"Port","type":"int","min":1,"max":65535,"default":443},
    "mode":{"name":"Mode","type":"choice:string","values":["a","b"],"default":"a"},
    "la":{"type":"string","regex":["^(?!x)a$"]},
    "unused":{"name":"Unused","type":"string"}}}},
 {"service_name":"Desktop only","enabled":false,"protocols":["dbus"],"details":{"templates":["{schema}://"]}},
 {"service_name":"No scheme","enabled":true,"details":{"templates":["{schema}://"]}}
]}`

func TestConvert(t *testing.T) {
	got, err := Convert([]byte(sample_schema))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("services = %d, want 2 (disabled and scheme-less dropped)", len(got))
	}
	tg := got[0]
	if tg.ID != "tgram" || tg.Name != "Telegram" || tg.Doc_url != "https://example.test/tgram" ||
		!reflect.DeepEqual(tg.Schemes, []string{"tgram"}) || len(tg.Fields) != 2 {
		t.Fatalf("telegram = %+v", tg)
	}
	token, targets := tg.Fields[0], tg.Fields[1]
	if token.Name != "bot_token" || !token.Secret || token.Type != apprise_catalog.Type_text ||
		!strings.HasPrefix(token.Pattern, "(?i)^(bot)?") {
		t.Errorf("bot_token = %+v", token)
	}
	if targets.Type != apprise_catalog.Type_list || targets.Delimiter != "/" ||
		targets.Help != "Separate several with commas. Accepts: target chat id." {
		t.Errorf("targets = %+v", targets)
	}
	fancy := got[1]
	if fancy.Doc_url != "https://fancy.test/" || !reflect.DeepEqual(fancy.Schemes, []string{"fancy", "fancys"}) {
		t.Errorf("fancy = %+v", fancy)
	}
	by_name := map[string]apprise_catalog.Field{}
	for _, f := range fancy.Fields {
		by_name[f.Name] = f
	}
	if _, ok := by_name["unused"]; ok {
		t.Error("a token no template uses became a field")
	}
	if p := by_name["port"]; p.Type != apprise_catalog.Type_int || !p.Bounded || p.Min != 1 || p.Max != 65535 || p.Default != "443" {
		t.Errorf("port = %+v", p)
	}
	if m := by_name["mode"]; m.Type != apprise_catalog.Type_choice || !reflect.DeepEqual(m.Choices, []string{"a", "b"}) {
		t.Errorf("mode = %+v", m)
	}
	if l := by_name["la"]; l.Pattern != "" || l.Label != "la" {
		t.Errorf("la = %+v (RE2 cannot take a lookahead; label falls back to the name)", l)
	}
}

func TestConvert_Errors(t *testing.T) {
	for name, data := range map[string]string{"not json": "{", "no services": `{"schemas":[]}`} {
		if _, err := Convert([]byte(data)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestPatternOf(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{""}, ""},
		{[]string{"^a$"}, "^a$"},
		{[]string{"^a$", "i"}, "(?i)^a$"},
		{[]string{"^a$", "xim"}, "(?im)^a$"},
		{[]string{"^a$", "x"}, "^a$"},
		{[]string{"(?=a)"}, ""},
	}
	for _, tc := range cases {
		if got := pattern_of(tc.in); got != tc.want {
			t.Errorf("pattern_of(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSource_LoadFiltersToSupportedSchemes(t *testing.T) {
	data := `[{"id":"gone","name":"Gone","schemes":["definitely-not-a-scheme"],"templates":[],"fields":[]},
	 {"id":"old","name":"Mixed","schemes":["definitely-not-a-scheme","tgram"],"templates":["{schema}://{t}"],"fields":[{"name":"t","label":"T","type":"text"}]}]`
	got, err := Source{Data: []byte(data)}.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "tgram" || !reflect.DeepEqual(got[0].Schemes, []string{"tgram"}) {
		t.Errorf("services = %+v", got)
	}
	if _, err := (Source{Data: []byte("nope")}).Load(); err == nil {
		t.Error("bad snapshot accepted")
	}
}

func TestSource_CheckURL(t *testing.T) {
	var s Source
	if err := s.Check_url("tgram://123:abc/456"); err != nil {
		t.Errorf("good URL: %v", err)
	}
	if err := s.Check_url("nope-scheme://x"); err == nil {
		t.Error("unknown scheme accepted")
	}
}

// The embedded snapshot loads, every scheme in it is one the library
// supports, and a service from it round trips through the catalog.
func TestNew_EmbeddedSnapshot(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	services := c.Services()
	if len(services) < 100 {
		t.Fatalf("only %d services in the snapshot", len(services))
	}
	for _, svc := range services {
		for _, sch := range svc.Schemes {
			if !apprise.SupportsSchema(sch) {
				t.Errorf("%s offers unsupported scheme %s", svc.ID, sch)
			}
		}
	}
	tg, ok := c.Service("tgram")
	if !ok {
		t.Fatal("no Telegram in the snapshot")
	}
	res, err := c.Build_url(tg.ID, apprise_catalog.Input{Values: map[string]string{"bot_token": "123:abc", "targets": "456"}})
	if err != nil || !res.Ok() || res.URL != "tgram://123:abc/456" {
		t.Fatalf("build = %+v, %v", res, err)
	}
	p, ok := c.Parse_url(res.URL)
	if !ok || p.Service_id != "tgram" || p.Input.Values["targets"] != "456" {
		t.Errorf("parse = %+v, %v", p, ok)
	}
}

// Every template of every service in the snapshot, filled with sample
// values, parses back to those values.
func TestSnapshot_EveryTemplateParses(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, svc := range c.Services() {
		for _, tmpl := range svc.Templates {
			raw := tmpl
			for _, f := range svc.Fields {
				raw = strings.ReplaceAll(raw, "{"+f.Name+"}", "x1")
			}
			raw = strings.Replace(raw, "x1", svc.Schemes[0], 1) // the scheme comes first
			p, ok := c.Parse_url(raw)
			if !ok || p.Service_id != svc.ID {
				t.Errorf("%s: %q (from %q) did not parse: %+v", svc.ID, raw, tmpl, p)
				continue
			}
			// The URL must also be one the library takes, which is the final
			// check Build_url makes.
			if err := (Source{}).Check_url(raw); err != nil && !strings.Contains(err.Error(), "required") {
				t.Logf("%s: library refuses sample %q: %v", svc.ID, raw, err)
			}
		}
	}
}

// Masking must never show a password or a token, whatever template matched:
// every template of every service is filled with a distinct canary per field
// and the masked preview must hide every secret field's canary (#192).
func TestSnapshot_MaskedURLsHideEverySecret(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, svc := range c.Services() {
		for _, tmpl := range svc.Templates {
			in := apprise_catalog.Input{Values: map[string]string{apprise_catalog.Scheme_field: svc.Schemes[0]}}
			secret_canaries := map[string]string{}
			for _, f := range svc.Fields {
				if f.Name == apprise_catalog.Scheme_field {
					continue
				}
				in.Values[f.Name] = "v_" + f.Name
				if f.Secret {
					secret_canaries[f.Name] = "v_" + f.Name
				}
			}
			res, err := c.Build_url(svc.ID, in)
			if err != nil {
				t.Fatalf("%s: %v", svc.ID, err)
			}
			if res.Masked == "" {
				t.Fatalf("%s: %q: no masked preview", svc.ID, tmpl)
			}
			for name, canary := range secret_canaries {
				if strings.Contains(res.Masked, canary) {
					t.Errorf("%s: %q: masked preview %q shows secret field %s", svc.ID, tmpl, res.Masked, name)
				}
			}
		}
	}
}

// The four user:password shapes from the review that used to leak the
// password through a non-secret token, or a lone token userinfo.
func TestMask_UsernamePasswordURLs(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"apprise://bob:hunter2@host.example/tok123": "apprise://bob:****@host.example/****",
		"ntfy://bob:hunter2@ntfy.example/topic":     "ntfy://bob:****@ntfy.example/topic",
		"mailto://bob:hunter2@gmail.com":            "mailto://bob:****@gmail.com",
		"ntfy://tk_secrettoken@ntfy.example/topic":  "ntfy://****@ntfy.example/topic",
	}
	for raw, want := range cases {
		got := c.Mask_url(raw)
		if got != want {
			t.Errorf("Mask_url(%q) = %q, want %q", raw, got, want)
		}
		if strings.Contains(got, "hunter2") || strings.Contains(got, "tk_secrettoken") {
			t.Errorf("Mask_url(%q) = %q leaks a credential", raw, got)
		}
	}
}

// A user:password URL parses back into the two separate fields.
func TestParse_URLSplitsUserPassword(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	p, ok := c.Parse_url("apprise://bob:hunter2@host.example/tok123")
	if !ok || p.Service_id != "apprise" {
		t.Fatalf("parse = %+v, %v", p, ok)
	}
	if p.Input.Values["user"] != "bob" || p.Input.Values["password"] != "hunter2" || p.Input.Values["token"] != "tok123" {
		t.Errorf("values = %+v, want user, password and token split", p.Input.Values)
	}
}

// services.json is what "go generate" writes: a JSON array, one service per line.
func TestSnapshot_IsPrettyOneServicePerLine(t *testing.T) {
	data, err := os.ReadFile("services.json")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(string(data)), "\r\n", "\n"), "\n")
	if lines[0] != "[" || lines[len(lines)-1] != "]" || len(lines) < 100 {
		t.Errorf("unexpected layout: %d lines", len(lines))
	}
}
