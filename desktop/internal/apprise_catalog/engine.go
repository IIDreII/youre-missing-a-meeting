package apprise_catalog

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const mask_text = "****"

// engine implements Catalog over a Source.
type engine struct {
	src       Source
	services  []Service
	by_id     map[string]int
	by_scheme map[string]int
	templates [][]template
}

// New builds a Catalog from src. Services whose templates or fields are
// unusable are dropped rather than failing the whole catalog; an error means
// the Source itself failed or nothing usable was left.
func New(src Source) (Catalog, error) {
	loaded, err := src.Load()
	if err != nil {
		return nil, fmt.Errorf("load services: %w", err)
	}
	e := &engine{src: src, by_id: map[string]int{}, by_scheme: map[string]int{}}
	type entry struct {
		svc       Service
		templates []template
	}
	var entries []entry
	for _, svc := range loaded {
		svc, templates, ok := normalize_service(svc)
		if !ok {
			continue
		}
		dup := false
		for _, other := range entries {
			dup = dup || other.svc.ID == svc.ID
		}
		if !dup {
			entries = append(entries, entry{svc, templates})
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].svc.Name) < strings.ToLower(entries[j].svc.Name)
	})
	for idx, en := range entries {
		e.services = append(e.services, en.svc)
		e.templates = append(e.templates, en.templates)
		e.by_id[en.svc.ID] = idx
		for _, sch := range en.svc.Schemes {
			if _, taken := e.by_scheme[sch]; !taken {
				e.by_scheme[sch] = idx
			}
		}
	}
	if len(e.services) == 0 {
		return nil, fmt.Errorf("no usable services")
	}
	return e, nil
}

// normalize_service parses a service's templates, drops the ones it cannot
// use, makes sure every template token has a field and the scheme field
// exists, and works out which fields are required.
func normalize_service(svc Service) (Service, []template, bool) {
	if svc.ID == "" || len(svc.Schemes) == 0 {
		return svc, nil, false
	}
	known := map[string]bool{}
	for _, f := range svc.Fields {
		known[f.Name] = true
	}
	var templates []template
	var raws []string
	for _, raw := range svc.Templates {
		t, err := parse_template(raw)
		if err != nil {
			continue
		}
		usable := true
		for _, tok := range t.tokens {
			if !known[tok] {
				usable = false
			}
		}
		if usable {
			templates = append(templates, t)
			raws = append(raws, raw)
		}
	}
	if len(templates) == 0 {
		return svc, nil, false
	}
	svc.Templates = raws

	var fields []Field
	scheme := Field{Name: Scheme_field, Label: "Scheme", Type: Type_choice, Required: true,
		Choices: svc.Schemes, Default: svc.Schemes[0]}
	for _, f := range svc.Fields {
		if f.Name == Scheme_field {
			continue
		}
		used := false
		required := true
		for _, t := range templates {
			if t.has(f.Name) {
				used = true
			} else {
				required = false
			}
		}
		if !used {
			continue
		}
		f.Required = required
		if f.Label == "" {
			f.Label = f.Name
		}
		if f.Type == "" {
			f.Type = Type_text
		}
		if f.Type == Type_list && f.Delimiter == "" {
			f.Delimiter = "/"
		}
		fields = append(fields, f)
	}
	svc.Fields = append([]Field{scheme}, fields...)
	return svc, templates, true
}

func (e *engine) Services() []Service {
	return append([]Service(nil), e.services...)
}

func (e *engine) Service(id string) (Service, bool) {
	idx, ok := e.by_id[id]
	if !ok {
		return Service{}, false
	}
	return e.services[idx], true
}

// normalized_values trims every value and turns a list into its items.
func normalized_values(svc Service, in Input) (map[string]string, map[string][]string) {
	values := map[string]string{}
	lists := map[string][]string{}
	for _, f := range svc.Fields {
		raw := strings.TrimSpace(in.Values[f.Name])
		if f.Type == Type_list {
			items := split_items(raw)
			if len(items) > 0 {
				lists[f.Name] = items
				values[f.Name] = strings.Join(items, ", ")
			}
			continue
		}
		if raw != "" {
			values[f.Name] = raw
		}
	}
	return values, lists
}

func split_items(raw string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' }) {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (e *engine) Build_url(service_id string, in Input) (Result, error) {
	idx, ok := e.by_id[service_id]
	if !ok {
		return Result{}, fmt.Errorf("unknown service %q", service_id)
	}
	svc := e.services[idx]
	values, lists := normalized_values(svc, in)
	res := Result{Errors: map[string]string{}, Warnings: map[string]string{}}

	scheme_field := svc.Fields[0]
	scheme := strings.ToLower(values[Scheme_field])
	if scheme == "" {
		scheme = scheme_field.Default
	}
	if !contains_fold(scheme_field.Choices, scheme) {
		res.Errors[Scheme_field] = "Choose one of: " + strings.Join(scheme_field.Choices, ", ")
		scheme = scheme_field.Default
	}

	for _, f := range svc.Fields[1:] {
		v, filled := values[f.Name]
		if !filled {
			continue
		}
		if msg, hard := check_value(f, v); msg != "" {
			if hard {
				res.Errors[f.Name] = msg
			} else {
				res.Warnings[f.Name] = msg
			}
		}
	}

	t := pick_template(e.templates[idx], values)
	for _, f := range svc.Fields[1:] {
		_, filled := values[f.Name]
		switch {
		case filled && !t.has(f.Name):
			if _, bad := res.Errors[f.Name]; !bad {
				res.Errors[f.Name] = "Not used together with the other fields you filled in"
			}
		case !filled && t.has(f.Name):
			res.Missing = append(res.Missing, f.Name)
		}
	}

	extra := clean_query(in.Query)
	res.Masked = mask_userinfo(assemble(svc, t, scheme, values, lists, extra, true, true))
	if res.Ok() {
		res.URL = assemble(svc, t, scheme, values, lists, extra, false, false)
		if err := e.src.Check_url(res.URL); err != nil {
			res.Errors[""] = strings.ReplaceAll(err.Error(), res.URL, res.Masked)
			res.URL = ""
		}
	}
	return res, nil
}

// check_value judges one non-empty value. hard is true when the URL cannot
// carry it; otherwise msg is only a doubt.
func check_value(f Field, v string) (msg string, hard bool) {
	switch f.Type {
	case Type_int:
		n, err := strconv.Atoi(v)
		if err != nil {
			return "Enter a whole number", true
		}
		if f.Bounded && (n < f.Min || n > f.Max) {
			return fmt.Sprintf("Enter a number from %d to %d", f.Min, f.Max), true
		}
	case Type_choice:
		if !contains_fold(f.Choices, v) {
			return "Choose one of: " + strings.Join(f.Choices, ", "), true
		}
	case Type_list:
		return "", false
	}
	if f.Pattern != "" {
		if re, err := regexp.Compile(f.Pattern); err == nil && !re.MatchString(v) {
			return "This does not look like a valid " + strings.ToLower(f.Label), false
		}
	}
	return "", false
}

// pick_template chooses the template that fits the filled fields best: none
// of them left over, then the fewest still missing, then the first listed.
func pick_template(templates []template, filled map[string]string) template {
	best := 0
	best_extra, best_miss := -1, -1
	for i, t := range templates {
		extra, miss := 0, 0
		for name := range filled {
			if name != Scheme_field && !t.has(name) {
				extra++
			}
		}
		for _, name := range t.tokens {
			if _, ok := filled[name]; !ok {
				miss++
			}
		}
		if best_extra < 0 || extra < best_extra || (extra == best_extra && miss < best_miss) {
			best, best_extra, best_miss = i, extra, miss
		}
	}
	return templates[best]
}

func contains_fold(list []string, v string) bool {
	for _, c := range list {
		if strings.EqualFold(c, v) {
			return true
		}
	}
	return false
}

// escape_value percent-encodes v for a URL. Slashes stay for a token that may
// hold a path, and colons stay unless a ":" separator sits beside the token:
// service tokens such as a Telegram bot token contain a colon and are written
// that way.
func escape_value(v string, keep_slash, keep_colon bool) string {
	e := strings.ReplaceAll(url.QueryEscape(v), "+", "%20")
	if keep_slash {
		e = strings.ReplaceAll(e, "%2F", "/")
	}
	if keep_colon {
		e = strings.ReplaceAll(e, "%3A", ":")
	}
	return e
}

// render_value is one field's text in the URL (or its masked preview).
func render_value(svc Service, t template, name string, values map[string]string, lists map[string][]string, masked, preview bool) string {
	f, _ := svc.Field_named(name)
	v, filled := values[name]
	if !filled {
		if preview {
			return "{" + name + "}"
		}
		return ""
	}
	if masked && f.Secret {
		return mask_text
	}
	if f.Type == Type_list {
		items := make([]string, len(lists[name]))
		for i, item := range lists[name] {
			items[i] = escape_value(item, false, true)
		}
		return strings.Join(items, f.Delimiter)
	}
	return escape_value(v, t.follows[name], !t.colon_next[name])
}

// assemble fills a template. With masked, secrets are hidden; with preview,
// empty fields show as {name} instead of nothing.
func assemble(svc Service, t template, scheme string, values map[string]string, lists map[string][]string, extra []string, masked, preview bool) string {
	var b strings.Builder
	b.WriteString(scheme)
	b.WriteString("://")
	for _, s := range t.segs {
		if s.token == "" {
			b.WriteString(s.literal)
			continue
		}
		b.WriteString(render_value(svc, t, s.token, values, lists, masked, preview))
	}
	var query []string
	for _, q := range t.query {
		if _, filled := values[q.token]; !filled && !preview {
			continue
		}
		query = append(query, q.key+"="+render_value(svc, t, q.token, values, lists, masked, preview))
	}
	for _, pair := range extra {
		if masked {
			pair = mask_pair(pair)
		}
		query = append(query, pair)
	}
	if len(query) > 0 {
		b.WriteString("?")
		b.WriteString(strings.Join(query, "&"))
	}
	return b.String()
}

// clean_query splits a user's "a=b&c=d" into its non-empty pairs.
func clean_query(q string) []string {
	var out []string
	for _, pair := range strings.Split(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(q), "?")), "&") {
		if pair = strings.TrimSpace(pair); pair != "" {
			out = append(out, pair)
		}
	}
	return out
}

var secret_key_re = regexp.MustCompile(`(?i)token|key|secret|pass|auth|sig|cred`)

// mask_pair hides the value of a query pair whose name suggests a secret.
func mask_pair(pair string) string {
	key, _, ok := strings.Cut(pair, "=")
	if ok && secret_key_re.MatchString(key) {
		return key + "=" + mask_text
	}
	return pair
}

// parse_regex is the pattern a template's path part must match.
func parse_regex(svc Service, t template) *regexp.Regexp {
	segs := append([]segment(nil), t.segs...)
	if n := len(segs); n > 0 && segs[n-1].token == "" {
		segs[n-1].literal = strings.TrimSuffix(segs[n-1].literal, "/")
	}
	var b strings.Builder
	b.WriteString("^")
	for i, s := range segs {
		switch {
		case s.token == "":
			b.WriteString(regexp.QuoteMeta(s.literal))
		case t.follows[s.token]:
			b.WriteString("(.*?)")
		default:
			if f, _ := svc.Field_named(s.token); f.Type == Type_list {
				b.WriteString("(.+?)")
			} else if i+1 < len(segs) && segs[i+1].token == "" && strings.HasPrefix(segs[i+1].literal, "@") {
				// A token sitting before an "@" is the userinfo: there a ":"
				// separates user from password, so this token must not
				// swallow "user:password" as one value.
				b.WriteString("([^/:@?#]+?)")
			} else {
				b.WriteString("([^/@?#]+?)")
			}
		}
	}
	b.WriteString("/?$")
	return regexp.MustCompile(b.String())
}

func unescape_value(v string) string {
	if u, err := url.PathUnescape(v); err == nil {
		return u
	}
	return v
}

// parse_with reads raw's path and query into form values using template t.
func parse_with(svc Service, t template, scheme, path, query string) (Input, bool) {
	// The authority's "@" must agree with the template: a pasted
	// "user:password@host" must not be crammed into a template whose shape
	// has no userinfo, where it would land in a visible non-secret field.
	if strings.Contains(authority_of(path), "@") != template_has_userinfo(t) {
		return Input{}, false
	}
	m := parse_regex(svc, t).FindStringSubmatch(path)
	if m == nil {
		return Input{}, false
	}
	in := Input{Values: map[string]string{Scheme_field: scheme}}
	i := 1
	for _, s := range t.segs {
		if s.token == "" {
			continue
		}
		f, _ := svc.Field_named(s.token)
		raw := m[i]
		i++
		if f.Type == Type_list {
			parts := strings.Split(raw, f.Delimiter)
			for j := range parts {
				parts[j] = unescape_value(parts[j])
			}
			in.Values[s.token] = strings.Join(parts, ", ")
			continue
		}
		in.Values[s.token] = unescape_value(raw)
	}
	taken := map[string]bool{}
	for _, q := range t.query {
		taken[q.key] = true
	}
	var rest []string
	for _, pair := range strings.Split(query, "&") {
		if pair == "" {
			continue
		}
		key, value, _ := strings.Cut(pair, "=")
		if tok := query_token(t, key); tok != "" {
			in.Values[tok] = unescape_value(value)
			continue
		}
		rest = append(rest, pair)
	}
	in.Query = strings.Join(rest, "&")
	return in, true
}

func query_token(t template, key string) string {
	for _, q := range t.query {
		if q.key == key {
			return q.token
		}
	}
	return ""
}

// authority_of is the part of a template path before the first "/", which is
// where a URL's "user:password@host" lives.
func authority_of(path string) string {
	if end := strings.IndexByte(path, '/'); end >= 0 {
		return path[:end]
	}
	return path
}

// template_has_userinfo reports whether the template places a literal "@"
// in the authority — before any "/", as "{user}@{host}" does. A "@" between
// later path tokens, as in "{secret}@{targets}", is not a userinfo.
func template_has_userinfo(t template) bool {
	for _, s := range t.segs {
		if s.token != "" {
			continue
		}
		at := strings.IndexByte(s.literal, '@')
		if at < 0 {
			if strings.IndexByte(s.literal, '/') >= 0 {
				return false // the authority ended before any "@"
			}
			continue
		}
		if strings.IndexByte(s.literal[:at], '/') >= 0 {
			return false
		}
		return true
	}
	return false
}

func split_url(raw string) (scheme, path, query string, ok bool) {
	scheme, rest, found := strings.Cut(strings.TrimSpace(raw), "://")
	if !found || scheme == "" {
		return "", "", "", false
	}
	path, query, _ = strings.Cut(rest, "?")
	return strings.ToLower(scheme), path, query, true
}

// parse_full finds the service and the template raw fits.
func (e *engine) parse_full(raw string) (idx int, t template, in Input, ok bool) {
	scheme, path, query, found := split_url(raw)
	if !found {
		return 0, t, in, false
	}
	idx, found = e.by_scheme[scheme]
	if !found {
		return 0, t, in, false
	}
	svc := e.services[idx]
	have_first := false
	var first_t template
	var first_in Input
	for _, cand := range e.templates[idx] {
		parsed, matched := parse_with(svc, cand, scheme, path, query)
		if !matched {
			continue
		}
		if !have_first {
			have_first, first_t, first_in = true, cand, parsed
		}
		if clean(svc, parsed) {
			return idx, cand, parsed, true
		}
	}
	if have_first {
		return idx, first_t, first_in, true
	}
	return 0, t, in, false
}

func (e *engine) Parse_url(raw string) (Parsed, bool) {
	idx, _, in, ok := e.parse_full(raw)
	if !ok {
		return Parsed{}, false
	}
	return Parsed{Service_id: e.services[idx].ID, Input: in}, true
}

// clean reports whether every value in in passes its field's checks, which
// tells apart templates whose shapes both fit a URL.
func clean(svc Service, in Input) bool {
	for name, v := range in.Values {
		f, ok := svc.Field_named(name)
		if !ok || name == Scheme_field {
			continue
		}
		if msg, _ := check_value(f, v); msg != "" {
			return false
		}
	}
	return true
}

func (e *engine) Validate_url(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("enter an Apprise URL such as tgram://token/chat_id")
	}
	if _, _, _, ok := split_url(raw); !ok {
		return fmt.Errorf("an Apprise URL starts with a scheme and ://, for example tgram://token/chat_id")
	}
	if err := e.src.Check_url(raw); err != nil {
		return fmt.Errorf("%s", strings.ReplaceAll(err.Error(), raw, e.Mask_url(raw)))
	}
	return nil
}

func (e *engine) Mask_url(raw string) string {
	scheme, _, _, ok := split_url(raw)
	if !ok {
		return "…"
	}
	idx, t, in, parsed := e.parse_full(raw)
	if !parsed {
		return scheme + "://…"
	}
	svc := e.services[idx]
	values, lists := normalized_values(svc, in)
	return mask_userinfo(assemble(svc, t, scheme, values, lists, clean_query(in.Query), true, false))
}

// mask_userinfo hides the credentials in a URL's authority: everything
// between the first ":" and the "@" is masked, and a lone userinfo entirely.
// Template matching can still mistake "user:password" for a single non-secret
// token, or a service may leave its userinfo field unmarked as a secret, so
// the preview must not trust the match alone. Colons are escaped in values
// that sit beside a ":" separator, so a literal ":" here is a real separator.
func mask_userinfo(masked string) string {
	sep := strings.Index(masked, "://")
	if sep < 0 {
		return masked
	}
	rest := masked[sep+3:]
	end := strings.IndexAny(rest, "/?")
	authority, tail := rest, ""
	if end >= 0 {
		authority, tail = rest[:end], rest[end:]
	}
	at := strings.LastIndexByte(authority, '@')
	if at < 0 {
		return masked
	}
	userinfo := authority[:at]
	if colon := strings.IndexByte(userinfo, ':'); colon >= 0 {
		userinfo = userinfo[:colon+1] + mask_text
	} else {
		userinfo = mask_text
	}
	return masked[:sep+3] + userinfo + authority[at:] + tail
}
