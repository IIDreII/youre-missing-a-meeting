package apprise_catalog

import (
	"fmt"
	"strings"
)

// segment is a run of a template: literal text, or a {token}.
type segment struct {
	literal string
	token   string
}

// query_param is a "key={token}" pair in a template's query string.
type query_param struct {
	key   string
	token string
}

// template is a parsed URL shape. The leading "{schema}://" is dropped: the
// scheme is handled apart from the rest.
type template struct {
	raw    string
	segs   []segment
	query  []query_param
	tokens []string // every token, in order, without the scheme
	// follows marks tokens that directly follow another token, as in
	// "{host}{path}": the later one may hold slashes.
	follows map[string]bool
	// colon_next marks tokens beside a ":" literal ("{user}:{password}"),
	// where a colon in the value must stay escaped.
	colon_next map[string]bool
}

func (t template) has(token string) bool {
	for _, n := range t.tokens {
		if n == token {
			return true
		}
	}
	return false
}

func parse_template(raw string) (template, error) {
	t := template{raw: raw, follows: map[string]bool{}, colon_next: map[string]bool{}}
	prefix := "{" + Scheme_field + "}://"
	if !strings.HasPrefix(raw, prefix) {
		return t, fmt.Errorf("template %q does not start with %s", raw, prefix)
	}
	path, query, has_query := strings.Cut(strings.TrimPrefix(raw, prefix), "?")
	segs, err := split_segments(path)
	if err != nil {
		return t, fmt.Errorf("template %q: %w", raw, err)
	}
	t.segs = segs
	for i, s := range segs {
		if s.token == "" {
			continue
		}
		t.tokens = append(t.tokens, s.token)
		if i > 0 && segs[i-1].token != "" {
			t.follows[s.token] = true
		}
		if i > 0 && strings.HasSuffix(segs[i-1].literal, ":") ||
			i+1 < len(segs) && strings.HasPrefix(segs[i+1].literal, ":") {
			t.colon_next[s.token] = true
		}
	}
	if has_query {
		for _, pair := range strings.Split(query, "&") {
			key, value, ok := strings.Cut(pair, "=")
			if !ok || key == "" || !strings.HasPrefix(value, "{") || !strings.HasSuffix(value, "}") {
				return t, fmt.Errorf("template %q: bad query part %q", raw, pair)
			}
			token := value[1 : len(value)-1]
			t.query = append(t.query, query_param{key: key, token: token})
			t.tokens = append(t.tokens, token)
		}
	}
	return t, nil
}

func split_segments(s string) ([]segment, error) {
	var out []segment
	for s != "" {
		open := strings.IndexByte(s, '{')
		if open < 0 {
			out = append(out, segment{literal: s})
			break
		}
		if open > 0 {
			out = append(out, segment{literal: s[:open]})
		}
		end := strings.IndexByte(s[open:], '}')
		if end < 0 {
			return nil, fmt.Errorf("unclosed {")
		}
		name := s[open+1 : open+end]
		if name == "" || name == Scheme_field {
			return nil, fmt.Errorf("bad token {%s}", name)
		}
		out = append(out, segment{token: name})
		s = s[open+end+1:]
	}
	return out, nil
}
