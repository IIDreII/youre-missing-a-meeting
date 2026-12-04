// Package apprise_catalog is a provider-agnostic description of the
// notification services an Apprise-style URL can reach, and the logic to turn
// a form of field values into such a URL and back.
//
// The settings UI depends only on the Catalog interface and the Service and
// Field descriptors in this file, so it renders any service without knowing
// its name. A Source supplies the descriptors (apprise_go reads a snapshot of
// apprise-go's schema); tests supply a fake.
package apprise_catalog

// Field_type is how a form should collect a field.
type Field_type string

const (
	// Type_text is a single-line string.
	Type_text Field_type = "text"
	// Type_int is a whole number, bounded by Min and Max when Bounded.
	Type_int Field_type = "int"
	// Type_choice is one of Choices.
	Type_choice Field_type = "choice"
	// Type_list is several values; the form takes them comma separated and
	// the URL joins them with Delimiter.
	Type_list Field_type = "list"
)

// Scheme_field is the name of the field holding the URL scheme. A service
// with several schemes (say a plain and a secure one) exposes them as the
// Choices of this field.
const Scheme_field = "schema"

// Field is one input of a service's form.
type Field struct {
	// Name keys the field in Input.Values and in templates as {Name}.
	Name  string     `json:"name"`
	Label string     `json:"label"`
	Type  Field_type `json:"type"`
	// Required is true when every URL template of the service needs it. New
	// works it out from the templates, whatever the Source says.
	Required bool `json:"required,omitempty"`
	// Secret fields are masked in previews and entered as passwords.
	Secret  bool   `json:"secret,omitempty"`
	Default string `json:"default,omitempty"`
	Help    string `json:"help,omitempty"`
	// Choices lists the valid values of a Type_choice field.
	Choices []string `json:"choices,omitempty"`
	// Min and Max bound a Type_int field when Bounded.
	Min     int  `json:"min,omitempty"`
	Max     int  `json:"max,omitempty"`
	Bounded bool `json:"bounded,omitempty"`
	// Pattern is an optional RE2 expression the value should match. A
	// mismatch is a warning, not an error: it is the provider's own check
	// and can be stricter than the service in practice.
	Pattern string `json:"pattern,omitempty"`
	// Delimiter joins the items of a Type_list field in the URL.
	Delimiter string `json:"delimiter,omitempty"`
}

// Service is one notification service.
type Service struct {
	// ID is unique and stable; the first scheme of the service.
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Doc_url     string `json:"doc_url,omitempty"`
	// Schemes are the URL schemes the service answers to.
	Schemes []string `json:"schemes"`
	// Templates are URL shapes such as "{schema}://{token}/{targets}". Query
	// parameters may appear as "?key={field}".
	Templates []string `json:"templates"`
	// Fields are the inputs the templates use, scheme first.
	Fields []Field `json:"fields"`
}

// Field_named returns the field called name.
func (s Service) Field_named(name string) (Field, bool) {
	for _, f := range s.Fields {
		if f.Name == name {
			return f, true
		}
	}
	return Field{}, false
}

// Input is what a form holds for one service.
type Input struct {
	// Values maps Field.Name to the text entered. Empty means unset.
	Values map[string]string
	// Query is extra "key=value&key=value" options appended to the URL.
	Query string
}

// Result is the outcome of building a URL from an Input.
type Result struct {
	// URL is the complete URL when Ok.
	URL string
	// Masked is a preview that is safe to show: secret values are hidden
	// and values still missing show as {name}.
	Masked string
	// Missing names the required fields still empty.
	Missing []string
	// Errors maps a field name to why its value cannot be used. The empty
	// name holds a problem with the URL as a whole.
	Errors map[string]string
	// Warnings maps a field name to a doubt that does not stop the URL.
	Warnings map[string]string
}

// Ok reports whether URL can be used.
func (r Result) Ok() bool { return len(r.Missing) == 0 && len(r.Errors) == 0 }

// Parsed is an existing URL taken back into form values.
type Parsed struct {
	Service_id string
	Input      Input
}

// Catalog is everything the UI needs. Implementations must be safe for
// concurrent use.
type Catalog interface {
	// Services lists every service, ordered by name.
	Services() []Service
	// Service finds a service by ID.
	Service(id string) (Service, bool)
	// Build_url makes a URL from the form values. The error is only for an
	// unknown service; problems with the values are in the Result.
	Build_url(service_id string, in Input) (Result, error)
	// Parse_url reads a URL back into form values. ok is false when the
	// scheme is unknown or the URL fits none of the service's templates.
	Parse_url(raw string) (parsed Parsed, ok bool)
	// Validate_url reports why raw is not a usable URL. It works for any
	// URL, including ones Parse_url cannot place in a form.
	Validate_url(raw string) error
	// Mask_url returns raw with its secrets hidden, safe to display.
	Mask_url(raw string) string
}

// Source supplies service descriptors and the final say on a URL. It is the
// seam to the notification library.
type Source interface {
	// Load returns the services this build can use.
	Load() ([]Service, error)
	// Check_url reports why the library would refuse raw.
	Check_url(raw string) error
}
