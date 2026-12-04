// Package apprise_go is the apprise_catalog.Source backed by apprise-go.
//
// apprise-go keeps its service metadata (templates, tokens, argument rules)
// in internal packages that other modules cannot import; the only public way
// to read it is the schema JSON its command prints with --schema. This
// package converts that JSON into apprise_catalog descriptors. A snapshot of
// the converted descriptors is embedded (services.json) and refreshed with
// go generate; at run time the snapshot is narrowed to the schemes the linked
// apprise-go actually supports, so a stale snapshot cannot offer a service the
// library would refuse.
package apprise_go

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/apprise_catalog"
)

type raw_schema struct {
	Schemas []raw_service `json:"schemas"`
}

type raw_service struct {
	Name             string      `json:"service_name"`
	Enabled          bool        `json:"enabled"`
	Protocols        []string    `json:"protocols"`
	Secure_protocols []string    `json:"secure_protocols"`
	Setup_url        string      `json:"setup_url"`
	Service_url      string      `json:"service_url"`
	Details          raw_details `json:"details"`
}

type raw_details struct {
	Templates []string             `json:"templates"`
	Tokens    map[string]raw_token `json:"tokens"`
}

type raw_token struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Private bool     `json:"private"`
	Default any      `json:"default"`
	Values  []string `json:"values"`
	Regex   []string `json:"regex"`
	Min     *float64 `json:"min"`
	Max     *float64 `json:"max"`
	Delim   []string `json:"delim"`
	Group   []string `json:"group"`
}

var token_re = regexp.MustCompile(`\{(\w+)\}`)

// Convert reads the JSON printed by "apprise --schema" and returns the
// services it describes. Disabled services (desktop-only integrations) and
// services without a scheme are left out.
func Convert(data []byte) ([]apprise_catalog.Service, error) {
	var schema raw_schema
	if err := json.Unmarshal(data, &schema); err != nil {
		return nil, fmt.Errorf("parse schema: %w", err)
	}
	var out []apprise_catalog.Service
	for _, rs := range schema.Schemas {
		if svc, ok := convert_service(rs); ok {
			out = append(out, svc)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("schema lists no services")
	}
	return out, nil
}

func convert_service(rs raw_service) (apprise_catalog.Service, bool) {
	schemes := append(append([]string(nil), rs.Protocols...), rs.Secure_protocols...)
	if !rs.Enabled || len(schemes) == 0 || len(rs.Details.Templates) == 0 {
		return apprise_catalog.Service{}, false
	}
	doc := rs.Setup_url
	if doc == "" {
		doc = rs.Service_url
	}
	svc := apprise_catalog.Service{
		ID:          schemes[0],
		Name:        rs.Name,
		Description: "URL scheme: " + strings.Join(schemes, ", "),
		Doc_url:     doc,
		Schemes:     schemes,
		Templates:   rs.Details.Templates,
	}
	seen := map[string]bool{apprise_catalog.Scheme_field: true}
	for _, tmpl := range rs.Details.Templates {
		for _, m := range token_re.FindAllStringSubmatch(tmpl, -1) {
			name := m[1]
			if seen[name] {
				continue
			}
			seen[name] = true
			tok, ok := rs.Details.Tokens[name]
			if !ok {
				continue
			}
			svc.Fields = append(svc.Fields, convert_token(name, tok, rs.Details.Tokens))
		}
	}
	return svc, true
}

func convert_token(name string, tok raw_token, all map[string]raw_token) apprise_catalog.Field {
	f := apprise_catalog.Field{Name: name, Label: tok.Name, Secret: tok.Private}
	if f.Label == "" {
		f.Label = name
	}
	if tok.Default != nil {
		f.Default = fmt.Sprint(tok.Default)
	}
	switch tok.Type {
	case "int":
		f.Type = apprise_catalog.Type_int
		if tok.Min != nil && tok.Max != nil {
			f.Min, f.Max, f.Bounded = int(*tok.Min), int(*tok.Max), true
		}
	case "choice:string":
		f.Type = apprise_catalog.Type_choice
		f.Choices = tok.Values
	case "list:string":
		f.Type = apprise_catalog.Type_list
		if len(tok.Delim) > 0 {
			f.Delimiter = tok.Delim[0]
		}
		f.Help = list_help(tok, all)
	default:
		f.Type = apprise_catalog.Type_text
	}
	f.Pattern = pattern_of(tok.Regex)
	return f
}

// list_help names what a list may hold, from the tokens grouped under it.
func list_help(tok raw_token, all map[string]raw_token) string {
	var names []string
	for _, g := range tok.Group {
		if member, ok := all[g]; ok && member.Name != "" {
			names = append(names, strings.ToLower(member.Name))
		}
	}
	help := "Separate several with commas."
	if len(names) > 0 {
		help += " Accepts: " + strings.Join(names, ", ") + "."
	}
	return help
}

// pattern_of turns apprise's [expression, flags] into an RE2 expression, or
// "" when RE2 cannot compile it (lookaheads and the like).
func pattern_of(regex []string) string {
	if len(regex) == 0 || regex[0] == "" {
		return ""
	}
	expr := regex[0]
	if len(regex) > 1 {
		var flags string
		for _, c := range regex[1] {
			if c == 'i' || c == 'm' || c == 's' {
				flags += string(c)
			}
		}
		if flags != "" {
			expr = "(?" + flags + ")" + expr
		}
	}
	if _, err := regexp.Compile(expr); err != nil {
		return ""
	}
	return expr
}
