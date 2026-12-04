package apprise_go

import (
	_ "embed"
	"encoding/json"
	"fmt"

	apprise "github.com/unraid/apprise-go"

	"github.com/dirtybirthdaycake/youre-missing-a-meeting/internal/apprise_catalog"
)

//go:generate go run ./gen

//go:embed services.json
var snapshot []byte

// Source reads the embedded snapshot and checks URLs with apprise-go.
type Source struct {
	// Data replaces the embedded snapshot; tests use it.
	Data []byte
}

// Load returns the snapshot's services, limited to the schemes the linked
// apprise-go supports.
func (s Source) Load() ([]apprise_catalog.Service, error) {
	data := s.Data
	if data == nil {
		data = snapshot
	}
	var all []apprise_catalog.Service
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, fmt.Errorf("read service snapshot: %w", err)
	}
	var out []apprise_catalog.Service
	for _, svc := range all {
		var schemes []string
		for _, sch := range svc.Schemes {
			if apprise.SupportsSchema(sch) {
				schemes = append(schemes, sch)
			}
		}
		if len(schemes) == 0 {
			continue
		}
		svc.Schemes = schemes
		svc.ID = schemes[0]
		out = append(out, svc)
	}
	return out, nil
}

// Check_url asks apprise-go whether it accepts raw.
func (Source) Check_url(raw string) error {
	return apprise.New().Add(raw)
}

// New is the catalog the app uses.
func New() (apprise_catalog.Catalog, error) {
	return apprise_catalog.New(Source{})
}
