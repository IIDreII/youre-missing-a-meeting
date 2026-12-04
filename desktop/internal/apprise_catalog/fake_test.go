package apprise_catalog

import (
	"errors"
	"strings"
)

// fake_source is a Source with fixed services and a URL check that refuses
// anything containing "refuse".
type fake_source struct {
	services []Service
	load_err error
	checked  []string
}

func (f *fake_source) Load() ([]Service, error) { return f.services, f.load_err }

func (f *fake_source) Check_url(raw string) error {
	f.checked = append(f.checked, raw)
	if strings.Contains(raw, "refuse") {
		return errors.New("rejected " + raw)
	}
	return nil
}

func demo_services() []Service {
	return []Service{
		{
			ID: "zeta", Name: "Zeta Chat", Schemes: []string{"zeta"},
			Templates: []string{"{schema}://{token}", "{schema}://{token}/{targets}"},
			Fields: []Field{
				{Name: "token", Label: "Bot Token", Type: Type_text, Secret: true, Pattern: `^[0-9]+:[a-z]+$`},
				{Name: "targets", Label: "Targets", Type: Type_list},
			},
		},
		{
			ID: "alpha", Name: "Alpha Mail", Description: "mail", Doc_url: "https://example.test/alpha",
			Schemes: []string{"alpha", "alphas"},
			Templates: []string{
				"{schema}://{host}/{token}",
				"{schema}://{user}:{password}@{host}:{port}/{token}?mode={mode}",
				"{schema}://{host}{path}/{token}",
			},
			Fields: []Field{
				{Name: "host", Label: "Host", Type: Type_text},
				{Name: "token", Label: "Token", Type: Type_text, Secret: true},
				{Name: "user", Label: "User", Type: Type_text},
				{Name: "password", Label: "Password", Type: Type_text, Secret: true},
				{Name: "port", Label: "Port", Type: Type_int, Bounded: true, Min: 1, Max: 65535},
				{Name: "mode", Label: "Mode", Type: Type_choice, Choices: []string{"fast", "slow"}},
				{Name: "path", Label: "Path", Type: Type_text},
			},
		},
	}
}
