package settings

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/apprise_catalog"
)

// fake_source feeds the real catalog engine fixed services, so the UI tests
// run without apprise-go. A URL containing "refuse" fails the final check.
type fake_source struct{ services []apprise_catalog.Service }

func (f fake_source) Load() ([]apprise_catalog.Service, error) { return f.services, nil }

func (f fake_source) Check_url(raw string) error {
	if strings.Contains(raw, "refuse") {
		return errors.New("library says no to " + raw)
	}
	return nil
}

func fake_services() []apprise_catalog.Service {
	svc := func(id, name string, schemes ...string) apprise_catalog.Service {
		return apprise_catalog.Service{
			ID: id, Name: name, Schemes: schemes, Doc_url: "https://docs.test/" + id,
			Templates: []string{"{schema}://{token}", "{schema}://{token}/{targets}"},
			Fields: []apprise_catalog.Field{
				{Name: "token", Label: "Access Token", Type: apprise_catalog.Type_text, Secret: true},
				{Name: "targets", Label: "Targets", Type: apprise_catalog.Type_list, Help: "Separate several with commas."},
			},
		}
	}
	out := []apprise_catalog.Service{
		svc("chatty", "Chatty Chat", "chat"),
		svc("pigeon", "Pigeon Post", "pigeon", "pigeons"),
		svc("zap", "Zap Alerts", "zap"),
	}
	out[1].Templates = []string{"{schema}://{user}:{password}@{host}:{port}/{token}"}
	out[1].Fields = []apprise_catalog.Field{
		{Name: "user", Label: "User", Type: apprise_catalog.Type_text},
		{Name: "password", Label: "Password", Type: apprise_catalog.Type_text, Secret: true},
		{Name: "host", Label: "Host", Type: apprise_catalog.Type_text},
		{Name: "port", Label: "Port", Type: apprise_catalog.Type_int, Bounded: true, Min: 1, Max: 65535, Default: "443"},
		{Name: "token", Label: "Token", Type: apprise_catalog.Type_text},
	}
	return out
}

// use_fake_catalog installs the fake services for one test.
func use_fake_catalog(t *testing.T, services []apprise_catalog.Service) {
	t.Helper()
	old := load_apprise_catalog
	load_apprise_catalog = func() (apprise_catalog.Catalog, error) {
		return apprise_catalog.New(fake_source{services})
	}
	reset_apprise_catalog()
	t.Cleanup(func() {
		load_apprise_catalog = old
		reset_apprise_catalog()
	})
}

// use_broken_catalog makes loading the catalog fail for one test.
func use_broken_catalog(t *testing.T) {
	t.Helper()
	old := load_apprise_catalog
	load_apprise_catalog = func() (apprise_catalog.Catalog, error) { return nil, errors.New("no snapshot") }
	reset_apprise_catalog()
	t.Cleanup(func() {
		load_apprise_catalog = old
		reset_apprise_catalog()
	})
}

func names_of(list []apprise_catalog.Service) []string {
	var out []string
	for _, s := range list {
		out = append(out, s.Name)
	}
	return out
}

func TestFilterServices(t *testing.T) {
	all := []apprise_catalog.Service{
		{Name: "Pushover", Schemes: []string{"pover"}},
		{Name: "Telegram", Schemes: []string{"tgram"}},
		{Name: "Matrix", Schemes: []string{"matrix", "matrixs"}},
		{Name: "Super Push", Schemes: []string{"spush"}},
		{Name: "Rocket Chat", Schemes: []string{"rocket", "rockets"}},
		{Name: "Mattermost", Schemes: []string{"mmost"}},
	}
	cases := []struct {
		query string
		want  []string
	}{
		{"", []string{"Pushover", "Telegram", "Matrix", "Super Push", "Rocket Chat", "Mattermost"}},
		{"   ", []string{"Pushover", "Telegram", "Matrix", "Super Push", "Rocket Chat", "Mattermost"}},
		{"tele", []string{"Telegram"}},
		{"TGRAM", []string{"Telegram"}},
		{"tgr", []string{"Telegram"}},
		{"push", []string{"Pushover", "Super Push"}},
		{"mat", []string{"Matrix", "Mattermost"}},
		{"matrixs", []string{"Matrix"}},
		{"matrix", []string{"Matrix"}},
		{"rocket chat", []string{"Rocket Chat"}},
		{"chat rocket", []string{"Rocket Chat"}},
		{"pover", []string{"Pushover"}},
		{"nothing like this", nil},
	}
	for _, tc := range cases {
		got := names_of(filter_services(all, tc.query))
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("filter %q = %v, want %v", tc.query, got, tc.want)
		}
	}
	// The caller's slice is not reordered.
	if all[0].Name != "Pushover" {
		t.Error("filter changed its input")
	}
}

func TestWordScore(t *testing.T) {
	svc := apprise_catalog.Service{Name: "Super Push", Schemes: []string{"spush", "spushs"}}
	cases := map[string]int{
		"super push": 0, // never reached through filter (words are split), still exact
		"super":      1,
		"spush":      1,
		"push":       2,
		"uper":       3,
		"pushs":      4,
		"zzz":        -1,
	}
	for word, want := range cases {
		if got := word_score(svc, word); got != want {
			t.Errorf("word_score(%q) = %d, want %d", word, got, want)
		}
	}
	if got := word_score(apprise_catalog.Service{Name: "Zap"}, "zap"); got != 0 {
		t.Errorf("exact name = %d", got)
	}
}

func TestBuildFormRows(t *testing.T) {
	svc := apprise_catalog.Service{Fields: []apprise_catalog.Field{
		{Name: "schema", Label: "Scheme", Type: apprise_catalog.Type_choice, Choices: []string{"a", "as"}, Default: "a", Required: true},
		{Name: "host", Label: "Host", Type: apprise_catalog.Type_text, Required: true},
		{Name: "port", Label: "Port", Type: apprise_catalog.Type_int, Bounded: true, Min: 1, Max: 9},
		{Name: "to", Label: "To", Type: apprise_catalog.Type_list, Help: "Separate several."},
		{Name: "mode", Label: "Mode", Type: apprise_catalog.Type_text, Default: "fast"},
	}}
	rows := build_form_rows(svc, map[string]string{"host": "h"})
	type summary struct{ label, placeholder, value string }
	var got []summary
	for _, r := range rows {
		got = append(got, summary{r.Label, r.Placeholder, r.Value})
	}
	want := []summary{
		{"Scheme *", "a", "a"},
		{"Host *", "", "h"},
		{"Port", "1 to 9", ""},
		{"To", "one, two, …", ""},
		{"Mode", "fast", ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %v\nwant   %v", got, want)
	}
	if !reflect.DeepEqual(rows[0].Options, []string{"a", "as"}) || rows[1].Options != nil {
		t.Errorf("options = %v / %v", rows[0].Options, rows[1].Options)
	}

	single := apprise_catalog.Service{Fields: []apprise_catalog.Field{
		{Name: "schema", Type: apprise_catalog.Type_choice, Choices: []string{"only"}},
		{Name: "t", Label: "T", Type: apprise_catalog.Type_text},
	}}
	if rows := build_form_rows(single, nil); len(rows) != 1 || rows[0].Field.Name != "t" {
		t.Errorf("a one-scheme service shows its scheme choice: %+v", rows)
	}
}

func TestInitialValues(t *testing.T) {
	with := apprise_catalog.Service{Fields: []apprise_catalog.Field{{Name: apprise_catalog.Scheme_field, Default: "x"}}}
	if got := initial_values(with); got[apprise_catalog.Scheme_field] != "x" {
		t.Errorf("initial = %v", got)
	}
	if got := initial_values(apprise_catalog.Service{}); len(got) != 0 {
		t.Errorf("initial without scheme field = %v", got)
	}
}

func TestMissingSummaryAndFieldMessage(t *testing.T) {
	svc := apprise_catalog.Service{Fields: []apprise_catalog.Field{
		{Name: "a", Label: "Alpha"}, {Name: "b", Label: "Beta"},
	}}
	if got := missing_summary(svc, apprise_catalog.Result{}); got != "" {
		t.Errorf("complete = %q", got)
	}
	res := apprise_catalog.Result{Missing: []string{"a", "b", "gone"}}
	if got := missing_summary(svc, res); got != "Still needed: Alpha, Beta" {
		t.Errorf("missing = %q", got)
	}
	res = apprise_catalog.Result{
		Errors:   map[string]string{"a": "bad"},
		Warnings: map[string]string{"a": "odd", "b": "odd b"},
	}
	for name, want := range map[string]string{"a": "bad", "b": "odd b", "c": ""} {
		if got := field_message(res, name); got != want {
			t.Errorf("field_message(%s) = %q, want %q", name, got, want)
		}
	}
}

func TestAppriseCatalogCache(t *testing.T) {
	old := load_apprise_catalog
	calls := 0
	load_apprise_catalog = func() (apprise_catalog.Catalog, error) {
		calls++
		return nil, errors.New("down")
	}
	reset_apprise_catalog()
	t.Cleanup(func() { load_apprise_catalog = old; reset_apprise_catalog() })
	for i := 0; i < 3; i++ {
		if cat, err := apprise_catalog_or_err(); cat != nil || err == nil {
			t.Fatalf("got %v, %v", cat, err)
		}
	}
	if calls != 1 {
		t.Errorf("loader ran %d times, want 1", calls)
	}
	reset_apprise_catalog()
	_, _ = apprise_catalog_or_err()
	if calls != 2 {
		t.Errorf("loader ran %d times after reset, want 2", calls)
	}
}

func TestAppriseSubtitle(t *testing.T) {
	use_fake_catalog(t, fake_services())
	cases := map[string]string{
		"":                   "Pick a service to finish",
		"chat://s3cret/room": "chat://****/room",
		"unknown://s3cret":   "unknown://…",
		"not a url":          "…",
	}
	for raw, want := range cases {
		if got := apprise_subtitle(raw); got != want {
			t.Errorf("apprise_subtitle(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestAppriseSubtitle_NoCatalog(t *testing.T) {
	use_broken_catalog(t)
	cases := map[string]string{
		"":                    "Pick a service to finish",
		"tgram://s3cret/room": "tgram://…",
		"garbage":             "…",
	}
	for raw, want := range cases {
		if got := apprise_subtitle(raw); got != want {
			t.Errorf("apprise_subtitle(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestAppriseURLMessage(t *testing.T) {
	use_fake_catalog(t, fake_services())
	if got := apprise_url_message("chat://tok"); got != "" {
		t.Errorf("good URL: %q", got)
	}
	if got := apprise_url_message("chat://refuse"); !strings.Contains(got, "library says no") || strings.Contains(got, "chat://refuse") {
		t.Errorf("refused URL: %q", got)
	}
	if got := apprise_url_message("plain words"); got == "" {
		t.Error("not a URL accepted")
	}

	use_broken_catalog(t)
	if got := apprise_url_message("tgram://tok/room"); got != "" {
		t.Errorf("fallback accepts a supported scheme: %q", got)
	}
	if got := apprise_url_message("nope://x"); !strings.Contains(got, "is not supported") {
		t.Errorf("fallback rejects an unsupported scheme: %q", got)
	}
}
