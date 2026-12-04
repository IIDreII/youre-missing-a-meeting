package settings

import (
	"fmt"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/apprise_catalog"
	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/config"
	w "github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/ui/widgets"
)

// service_button is the picker row whose text starts with name.
func service_button(root fyne.CanvasObject, name string) *widget.Button {
	for _, o := range visible_objects(root) {
		if b, ok := o.(*widget.Button); ok && strings.HasPrefix(b.Text, name) {
			return b
		}
	}
	return nil
}

func service_buttons(root fyne.CanvasObject) []*widget.Button {
	var out []*widget.Button
	for _, o := range visible_objects(root) {
		if b, ok := o.(*widget.Button); ok {
			out = append(out, b)
		}
	}
	return out
}

func visible_texts(root fyne.CanvasObject) string {
	var b strings.Builder
	for _, o := range visible_objects(root) {
		if txt, ok := o.(*w.Text); ok {
			b.WriteString(txt.Text + "|")
		}
	}
	return b.String()
}

// apprise_state is a settings state with one Apprise webhook and its pane
// shown, open.
func apprise_state(t *testing.T, url string) (*state, fyne.CanvasObject) {
	t.Helper()
	sync_seams(t)
	cfg := sample_settings()
	cfg.Webhooks = []config.WebhookConfig{{URL: url, Format: config.FormatApprise}}
	s := new_test_state(t, cfg, func(config.Settings) error { return nil })
	s.open_hooks[0] = true
	return s, shown(t, s, pane_webhooks)
}

func TestAppriseEditor_PickFillAndPreview(t *testing.T) {
	use_fake_catalog(t, fake_services())
	s, root := apprise_state(t, "")
	if !strings.Contains(visible_texts(root), "Pick a service to finish|") {
		t.Errorf("subtitle: %s", visible_texts(root))
	}
	if service_button(root, "Chatty Chat") == nil || service_button(root, "Zap Alerts") == nil {
		t.Fatal("the picker lists the services")
	}

	// Filter, then pick.
	filter := entry_placeholder(root, "Search services, e.g. telegram or pushover")
	filter.SetText("zap")
	if service_button(root, "Chatty Chat") != nil || service_button(root, "Zap Alerts") == nil {
		t.Error("filter should leave only Zap Alerts")
	}
	filter.SetText("nothing")
	if !strings.Contains(visible_texts(root), "No service matches.") {
		t.Errorf("no-match note missing: %s", visible_texts(root))
	}
	filter.SetText("chat")
	service_button(root, "Chatty Chat").OnTapped()

	// The form is generated from the fields, required ones starred, and the
	// service list is gone.
	root = s.pane_host
	text := visible_texts(root)
	for _, want := range []string{"Chatty Chat|", "Access Token *|", "Targets|", "URL preview|", "Still needed: Access Token|", "chat://{token}|"} {
		if !strings.Contains(text, want) {
			t.Errorf("form is missing %q in %s", want, text)
		}
	}
	if service_button(root, "Zap Alerts") != nil {
		t.Error("picker still shown after a choice")
	}
	if s.cfg.Webhooks[0].URL != "" {
		t.Errorf("URL before the form is complete = %q", s.cfg.Webhooks[0].URL)
	}

	// Typing builds the URL; the preview hides the secret, the URL does not.
	token := of_type[*widget.Entry](root)
	var token_entry *widget.Entry
	for _, e := range token {
		if e.Password {
			token_entry = e
		}
	}
	if token_entry == nil {
		t.Fatal("a secret field is a password entry")
	}
	token_entry.SetText("s3cret")
	if got := s.cfg.Webhooks[0].URL; got != "chat://s3cret" {
		t.Errorf("URL = %q", got)
	}
	text = visible_texts(root)
	if !strings.Contains(text, "chat://****|") || strings.Contains(text, "s3cret") {
		t.Errorf("preview must mask the secret: %s", text)
	}
	if strings.Contains(text, "Still needed") {
		t.Errorf("complete form still says what is needed: %s", text)
	}
	if !strings.Contains(text, "chat://****|") {
		t.Errorf("subtitle masks the URL: %s", text)
	}

	entry_placeholder(root, "one, two, …").SetText("room1, room2")
	if got := s.cfg.Webhooks[0].URL; got != "chat://s3cret/room1/room2" {
		t.Errorf("URL with targets = %q", got)
	}

	// Emptying a required field takes the URL away again.
	token_entry.SetText("")
	if got := s.cfg.Webhooks[0].URL; got != "" {
		t.Errorf("URL after clearing the token = %q", got)
	}
	if !strings.Contains(visible_texts(root), "Still needed: Access Token|") {
		t.Error("the missing field is named again")
	}
}

func TestAppriseEditor_RawURLFollowsFormAndFormFollowsRaw(t *testing.T) {
	use_fake_catalog(t, fake_services())
	s, root := apprise_state(t, "")
	service_button(root, "Chatty Chat").OnTapped()
	root = s.pane_host
	for _, e := range of_type[*widget.Entry](root) {
		if e.Password {
			e.SetText("tok")
		}
	}
	raw := entry_placeholder(root, "tgram://bot_token/chat_id")
	if raw == nil || raw.Text != "chat://tok" {
		t.Fatalf("the raw box mirrors the form: %v", raw)
	}

	// Pasting a different service's URL switches the form.
	raw.SetText("  zap://abc/x1/x2  ")
	if got := s.cfg.Webhooks[0].URL; got != "zap://abc/x1/x2" {
		t.Errorf("URL = %q", got)
	}
	text := visible_texts(root)
	if !strings.Contains(text, "Zap Alerts|") || !strings.Contains(text, "zap://****/x1/x2|") {
		t.Errorf("form did not follow the raw URL: %s", text)
	}
	if e := entry_with(root, "x1, x2"); e == nil {
		t.Error("list field shows the parsed items")
	}

	// A URL no service fits goes back to the picker; the URL is kept as typed.
	raw.SetText("mystery://thing")
	if got := s.cfg.Webhooks[0].URL; got != "mystery://thing" {
		t.Errorf("URL = %q", got)
	}
	if service_button(root, "Zap Alerts") == nil {
		t.Error("the picker should come back")
	}

	// A broken raw URL is flagged under the raw box.
	raw.SetText("not a url")
	if !strings.Contains(texts(root), "an Apprise URL starts with a scheme") {
		t.Errorf("no problem shown: %s", texts(root))
	}
	raw.SetText("zap://refuse")
	if !strings.Contains(texts(root), "library says no") {
		t.Errorf("library refusal not shown: %s", texts(root))
	}
}

func TestAppriseEditor_SavedURLOpensInFormAndIsNotRewritten(t *testing.T) {
	use_fake_catalog(t, fake_services())
	saved := "chat://s3cret/room%231"
	s, root := apprise_state(t, saved)
	text := visible_texts(root)
	if !strings.Contains(text, "Chatty Chat|") || !strings.Contains(text, "chat://****/room%231|") {
		t.Errorf("saved URL not in the form: %s", text)
	}
	if service_button(root, "Zap Alerts") != nil {
		t.Error("a recognised URL skips the picker")
	}
	if got := s.cfg.Webhooks[0].URL; got != saved {
		t.Errorf("opening the pane rewrote the URL to %q", got)
	}
	if e := entry_with(root, "room#1"); e == nil {
		t.Error("the target is shown unescaped")
	}
	if strings.Contains(visible_texts(root), "s3cret") {
		t.Error("the secret is on screen")
	}

	// Change service goes back to the picker and keeps the URL until a new
	// service is chosen.
	button(root, "Change service").Tapped(nil)
	if service_button(root, "Zap Alerts") == nil || s.cfg.Webhooks[0].URL != saved {
		t.Error("Change service should show the picker and keep the URL")
	}
	service_button(root, "Zap Alerts").OnTapped()
	if s.cfg.Webhooks[0].URL != "" {
		t.Errorf("picking a service starts a new URL, got %q", s.cfg.Webhooks[0].URL)
	}
}

func TestAppriseEditor_UnrecognisedSavedURLShowsRaw(t *testing.T) {
	use_fake_catalog(t, fake_services())
	_, root := apprise_state(t, "mystery://abc")
	raw := entry_placeholder(root, "tgram://bot_token/chat_id")
	if raw == nil || raw.Text != "mystery://abc" || !raw.Visible() {
		t.Fatal("an unknown URL opens in the raw box")
	}
	if service_button(root, "Chatty Chat") == nil {
		t.Error("the picker is available")
	}
	// The advanced box is visible without opening it.
	found := false
	for _, o := range visible_objects(root) {
		if o == raw {
			found = true
		}
	}
	if !found {
		t.Error("raw box hidden for a URL the form cannot show")
	}
}

func TestAppriseEditor_RawBoxHiddenUntilAdvancedOpened(t *testing.T) {
	use_fake_catalog(t, fake_services())
	_, root := apprise_state(t, "")
	raw := entry_placeholder(root, "tgram://bot_token/chat_id")
	visible := func() bool {
		for _, o := range visible_objects(root) {
			if o == raw {
				return true
			}
		}
		return false
	}
	if visible() {
		t.Error("raw box shown before Advanced is opened")
	}
	toggle := of_type[*w.SectionToggle](root)
	var adv *w.SectionToggle
	for _, tg := range toggle {
		if strings.HasPrefix(tg.Label, "Advanced") {
			adv = tg
		}
	}
	if adv == nil {
		t.Fatal("no Advanced toggle")
	}
	adv.Tapped(nil)
	if !visible() {
		t.Error("raw box hidden after opening Advanced")
	}
	adv.Tapped(nil)
	if visible() {
		t.Error("raw box shown after closing Advanced")
	}
}

func TestAppriseEditor_ChoiceIntAndErrors(t *testing.T) {
	use_fake_catalog(t, fake_services())
	s, root := apprise_state(t, "")
	service_button(root, "Pigeon Post").OnTapped()
	root = s.pane_host

	selects := of_type[*widget.Select](root)
	if len(selects) != 1 || selects[0].Selected != "pigeon" {
		t.Fatalf("scheme select = %+v", selects)
	}
	set := func(placeholder, v string) { entry_placeholder(root, placeholder).SetText(v) }
	entries := of_type[*widget.Entry](root)
	// Field order: user, password, host, port, token.
	var plain []*widget.Entry
	for _, e := range entries {
		if e.PlaceHolder != "Search services, e.g. telegram or pushover" && e.PlaceHolder != "tgram://bot_token/chat_id" && e.PlaceHolder != "X-Team: platform" {
			plain = append(plain, e)
		}
	}
	if len(plain) != 5 {
		t.Fatalf("entries = %d", len(plain))
	}
	plain[0].SetText("me")
	plain[1].SetText("pw")
	plain[2].SetText("host.test")
	set("1 to 65535", "99999")
	plain[4].SetText("tok")
	if !strings.Contains(visible_texts(root), "Enter a number from 1 to 65535|") {
		t.Errorf("range error missing: %s", visible_texts(root))
	}
	if s.cfg.Webhooks[0].URL != "" {
		t.Errorf("URL with a bad port = %q", s.cfg.Webhooks[0].URL)
	}
	plain[3].SetText("8080")
	if got := s.cfg.Webhooks[0].URL; got != "pigeon://me:pw@host.test:8080/tok" {
		t.Errorf("URL = %q", got)
	}
	selects[0].SetSelected("pigeons")
	if got := s.cfg.Webhooks[0].URL; got != "pigeons://me:pw@host.test:8080/tok" {
		t.Errorf("URL with the second scheme = %q", got)
	}
	if !strings.Contains(visible_texts(root), "pigeons://me:****@host.test:8080/tok|") {
		t.Errorf("preview: %s", visible_texts(root))
	}
}

func TestAppriseEditor_LibraryRefusalShownUnderPreview(t *testing.T) {
	use_fake_catalog(t, fake_services())
	s, root := apprise_state(t, "")
	service_button(root, "Zap Alerts").OnTapped()
	root = s.pane_host
	for _, e := range of_type[*widget.Entry](root) {
		if e.Password {
			e.SetText("refuse")
		}
	}
	if s.cfg.Webhooks[0].URL != "" || !strings.Contains(visible_texts(root), "library says no to zap://****") {
		t.Errorf("url=%q text=%s", s.cfg.Webhooks[0].URL, visible_texts(root))
	}
}

func TestAppriseEditor_LongListIsCapped(t *testing.T) {
	var many []apprise_catalog.Service
	for i := 0; i < 30; i++ {
		many = append(many, apprise_catalog.Service{
			ID: fmt.Sprintf("s%02d", i), Name: fmt.Sprintf("Service %02d", i), Schemes: []string{fmt.Sprintf("s%02d", i)},
			Templates: []string{"{schema}://{t}"},
			Fields:    []apprise_catalog.Field{{Name: "t", Label: "T", Type: apprise_catalog.Type_text}},
		})
	}
	use_fake_catalog(t, many)
	_, root := apprise_state(t, "")
	if got := len(service_buttons(root)); got != apprise_result_limit {
		t.Errorf("shown = %d, want %d", got, apprise_result_limit)
	}
	if !strings.Contains(visible_texts(root), "22 more. Keep typing to narrow the list.|") {
		t.Errorf("overflow note: %s", visible_texts(root))
	}
	entry_placeholder(root, "Search services, e.g. telegram or pushover").SetText("service 07")
	if got := len(service_buttons(root)); got != 1 {
		t.Errorf("filtered = %d", got)
	}
}

func TestAppriseEditor_CatalogUnavailableFallsBackToRaw(t *testing.T) {
	use_broken_catalog(t)
	s, root := apprise_state(t, "tgram://tok/room")
	text := visible_texts(root)
	if !strings.Contains(text, apprise_catalog_notice+"|") {
		t.Errorf("no notice: %s", text)
	}
	if !strings.Contains(text, "tgram://… ·") || strings.Contains(text, "tok") {
		t.Errorf("subtitle without a catalog: %s", text)
	}
	raw := entry_placeholder(root, "tgram://bot_token/chat_id")
	if raw == nil || raw.Text != "tgram://tok/room" {
		t.Fatal("raw box missing")
	}
	raw.SetText("pover://u@t")
	if got := s.cfg.Webhooks[0].URL; got != "pover://u@t" {
		t.Errorf("URL = %q", got)
	}
	raw.SetText("nope://x")
	if !strings.Contains(visible_texts(root), "is not supported") {
		t.Errorf("unsupported scheme not flagged: %s", visible_texts(root))
	}
	if len(service_buttons(root)) != 0 {
		t.Error("no picker without a catalog")
	}
}

func TestAppriseEditor_FormatChipSwapsUrlArea(t *testing.T) {
	use_fake_catalog(t, fake_services())
	sync_seams(t)
	cfg := sample_settings()
	s := new_test_state(t, cfg, func(config.Settings) error { return nil })
	s.open_hooks[0] = true
	root := shown(t, s, pane_webhooks)
	if entry_with(root, "https://hooks.example.com/x") == nil {
		t.Fatal("the Slack webhook shows its URL")
	}

	chip(root, "Apprise").Tapped(nil)
	if s.cfg.Webhooks[0].Format != config.FormatApprise {
		t.Fatal("format not switched")
	}
	if service_button(root, "Chatty Chat") == nil {
		t.Error("the Apprise picker replaces the URL box")
	}
	// The Slack URL is no Apprise URL, so it stays visible in the raw box.
	if raw := entry_placeholder(root, "tgram://bot_token/chat_id"); raw == nil || raw.Text != "https://hooks.example.com/x" || !raw.Visible() {
		t.Error("the old URL should show in the raw box")
	}

	service_button(root, "Zap Alerts").OnTapped()
	for _, e := range of_type[*widget.Entry](s.pane_host) {
		if e.Password {
			e.SetText("abc")
		}
	}
	if s.cfg.Webhooks[0].URL != "zap://abc" {
		t.Fatalf("URL = %q", s.cfg.Webhooks[0].URL)
	}

	// Going back to a plain format shows the URL the form built.
	chip(s.pane_host, "JSON").Tapped(nil)
	if s.cfg.Webhooks[0].Format != config.FormatJSON {
		t.Fatal("format not switched back")
	}
	if entry_with(s.pane_host, "zap://abc") == nil {
		t.Error("the plain box does not show the built URL")
	}
	if service_button(s.pane_host, "Chatty Chat") != nil {
		t.Error("picker still shown for JSON")
	}
	// The plain box complains about a non-http URL as before.
	if !strings.Contains(visible_texts(s.pane_host), "Webhook URLs start with https://.") {
		t.Errorf("plain URL check: %s", visible_texts(s.pane_host))
	}
}

func TestWebhookURLMessage_Apprise(t *testing.T) {
	use_fake_catalog(t, fake_services())
	if got := webhook_url_message(config.WebhookConfig{Format: config.FormatApprise, URL: "chat://x"}); got != "" {
		t.Errorf("good Apprise URL: %q", got)
	}
	if got := webhook_url_message(config.WebhookConfig{Format: config.FormatApprise, URL: "https"}); got == "" {
		t.Error("bad Apprise URL accepted")
	}
	if got := webhook_subtitle_for(config.WebhookConfig{Format: config.FormatApprise}); got != "Pick a service to finish" {
		t.Errorf("empty Apprise subtitle = %q", got)
	}
}

// webhook_subtitle_for runs webhook_subtitle on a one-webhook state.
func webhook_subtitle_for(wh config.WebhookConfig) string {
	s := &state{cfg: config.Settings{Webhooks: []config.WebhookConfig{wh}}}
	return s.webhook_subtitle(0)
}
