package caddyconfig

import "strings"

// This file describes the kcaddy.yaml schema as data: every section, object
// and key the decoders accept, with the rules they enforce. The decoders do
// not read it. catalog_test.go binds the two: each key set must equal the
// decoder's allowlist, and every Required, Enum, Min, Max and Pattern must be
// rejected by Decode or Validate when violated.

// FieldType is the value shape of one catalogue field.
type FieldType string

const (
	FieldString     FieldType = "string"
	FieldText       FieldType = "text" // multi-line
	FieldBool       FieldType = "bool"
	FieldInt        FieldType = "int"
	FieldEnum       FieldType = "enum"
	FieldStringList FieldType = "string_list"
	FieldRef        FieldType = "ref"      // name of an object in RefTarget
	FieldRefList    FieldType = "ref_list" // list of such names
	FieldObject     FieldType = "object"   // no Fields: a free-form name to value mapping
	FieldObjectList FieldType = "object_list"
	FieldOneOf      FieldType = "one_of"  // exactly one of Variants
	FieldClauses    FieldType = "clauses" // list of matcher clauses, each an object with one key
	FieldAny        FieldType = "any"
)

// Field describes one key of a kcaddy.yaml object. On a string_list, Pattern,
// AdvisoryPattern, Enum and MaxLen apply to each item. Both patterns are RE2
// expressions searched for in the value; one that must cover the whole value
// carries its own ^ and $.
type Field struct {
	Key             string
	Type            FieldType
	Required        bool
	Default         any
	Pattern         string // enforced by the decoder or Validate
	AdvisoryPattern string // design-only rule; never enforced by Validate
	Enum            []string
	Min, Max        *int
	MaxLen          int     // 0 = default for the type
	RefTarget       string  // section id, for ref and ref_list
	ExclusiveGroup  string  // at most one field of a group may be set
	Fields          []Field // object, object_list; clause keys for clauses
	// Variants of a one_of. A variant's Key is a label, not a YAML key: the
	// value sits directly under the one_of field and consumers tell variants
	// apart by Type. Enum stays a string list: the bool variant of tls
	// ("disabled") carries Enum "false" for the boolean false.
	Variants []Field
}

// SectionKind is how a section's objects sit in the document.
type SectionKind string

const (
	KindSingleton SectionKind = "singleton" // one object at YAMLPath
	KindMap       SectionKind = "map"       // named objects under YAMLPath
	KindList      SectionKind = "list"      // list at YAMLPath, items named by KeyField
)

// Section is one editable part of kcaddy.yaml.
type Section struct {
	ID          string
	YAMLPath    string // "" for the document root
	Kind        SectionKind
	KeyField    string // field that names a list item
	NamePattern string // enforced by the decoder on map keys; "" where it accepts any name
	Templatable bool
	Group       string
	Label       string
	Fields      []Field
}

// Input caps, by kind of text. The decoders enforce no length.
const (
	maxLenName = 64  // names; caddycompile cuts sitename and group to 64 for file names
	maxLenLine = 512 // header lines, regex patterns and other single-line text
	maxLenURI  = 2048
	maxLenText = 8192
)

// headerSetPattern is isHeaderKV as a pattern: the value holds ": " anywhere.
const headerSetPattern = `: `

// Catalog returns every section of the kcaddy.yaml schema, in display order.
// Each call builds a fresh value, so callers may modify the result.
func Catalog() []Section {
	// The decoder checks profile keys against this pattern for matchers and
	// reverse_proxy only; header and filter keys and sitenames are free-form.
	name := matcherAtNameRE.String()
	return []Section{
		{
			ID: "document", YAMLPath: "", Kind: KindSingleton,
			Group: "global_settings", Label: "Document",
			Fields: []Field{boolField("force_rebuild")},
		},
		{
			ID: "paths", YAMLPath: "paths", Kind: KindSingleton, Templatable: true,
			Group: "global_settings", Label: "Paths", Fields: pathsFields(),
		},
		{
			ID: "coraza", YAMLPath: "coraza", Kind: KindSingleton, Templatable: true,
			Group: "global_settings", Label: "Coraza", Fields: corazaFields(),
		},
		{
			ID: "fingerprints", YAMLPath: "fingerprints", Kind: KindSingleton, Templatable: true,
			Group: "global_settings", Label: "Fingerprints",
			Fields: []Field{{Key: "ja4h", Type: FieldBool, Default: DefaultFingerprintsConfig().JA4H}},
		},
		{
			ID: "honeypot", YAMLPath: "honeypot", Kind: KindSingleton, Templatable: true,
			Group: "global_settings", Label: "Honeypot", Fields: honeypotFields(),
		},
		{
			ID: "caddyfile", YAMLPath: "Caddyfile", Kind: KindSingleton, Templatable: true,
			Group: "main_site", Label: "Main site", Fields: caddyfileFields(),
		},
		{
			ID: "headers", YAMLPath: "helpers.headers", Kind: KindMap, Templatable: true,
			Group: "response_headers", Label: "Response headers",
			Fields: append(headerSetStripFields(), boolField("defer")),
		},
		{
			ID: "filters", YAMLPath: "helpers.filters", Kind: KindMap, Templatable: true,
			Group: "filters", Label: "Filters", Fields: filterFields(),
		},
		{
			// The decoder accepts two forms for a matcher profile
			// (decodeMatcherProfile):
			//   - a bare list of clauses: `<key>: [{host: a}, ...]`. Every
			//     profile of the edge corpus is written this way;
			//   - an object: `<key>: {name: <at-name>, clauses: [...]}`.
			// Fields describes the object form; the bare list is the value of
			// its clauses field. Consumers must write back the form they read.
			ID: "matchers", YAMLPath: "helpers.matchers", Kind: KindMap, NamePattern: name, Templatable: true,
			Group: "matchers", Label: "Matchers",
			Fields: []Field{
				{Key: "name", Type: FieldString, Pattern: name, MaxLen: maxLenName},
				{Key: "clauses", Type: FieldClauses, Fields: clauseFields()},
			},
		},
		{
			ID: "reverse_proxy", YAMLPath: "helpers.reverse_proxy", Kind: KindMap, NamePattern: name, Templatable: true,
			Group: "reverse_proxy", Label: "Reverse proxy", Fields: reverseProxyFields(),
		},
		{
			ID: "sites", YAMLPath: "sites", Kind: KindList, KeyField: "sitename", Templatable: true,
			Group: "site", Label: "Sites", Fields: siteFields(),
		},
	}
}

// SectionByID returns the section with the given id.
func SectionByID(id string) (Section, bool) {
	for _, s := range Catalog() {
		if s.ID == id {
			return s, true
		}
	}
	return Section{}, false
}

// SectionIDs returns the section ids in catalogue order.
func SectionIDs() []string {
	sections := Catalog()
	ids := make([]string, len(sections))
	for i, s := range sections {
		ids[i] = s.ID
	}
	return ids
}

// objectAt places each object id in the catalogue: a section id, then the keys
// of nested fields. root and helpers have no place of their own; their keys
// follow from the section YAML paths.
var objectAt = map[string][]string{
	"root":                                nil,
	"helpers":                             nil,
	"paths":                               {"paths"},
	"coraza":                              {"coraza"},
	"coraza.rotation":                     {"coraza", "rotation"},
	"fingerprints":                        {"fingerprints"},
	"honeypot":                            {"honeypot"},
	"sites.honeypot":                      {"sites", "honeypot"},
	"caddyfile":                           {"caddyfile"},
	"caddyfile.trusted_proxies":           {"caddyfile", "trusted_proxies"},
	"headers.profile":                     {"headers"},
	"filters.profile":                     {"filters"},
	"matchers.profile":                    {"matchers"},
	"matchers.clause":                     {"matchers", "clauses"},
	"reverse_proxy.profile":               {"reverse_proxy"},
	"reverse_proxy.transport":             {"reverse_proxy", "transport"},
	"reverse_proxy.header_set_strip":      {"reverse_proxy", "header_up"},
	"reverse_proxy.handle_response":       {"reverse_proxy", "handle_response"},
	"reverse_proxy.handle_response.error": {"reverse_proxy", "handle_response", "error"},
	"sites.site":                          {"sites"},
	"handle":                              {"sites", "handle"},
	"root_block":                          {"sites", "root"},
	"rewrite":                             {"sites", "rewrites"},
	"http":                                {"sites", "http"},
	"respond":                             {"sites", "respond"},
	"log":                                 {"sites", "log"},
	"error":                               {"sites", "error"},
}

// ObjectKeys returns the catalogue key set for one object id, or nil for an
// unknown id. An object used in several places (handle, error, ...) has one id.
func ObjectKeys(objectID string) map[string]bool {
	at, ok := objectAt[objectID]
	if !ok {
		return nil
	}
	out := map[string]bool{}
	if at == nil {
		for _, s := range Catalog() {
			top, rest, nested := strings.Cut(s.YAMLPath, ".")
			switch {
			case objectID == "helpers":
				if nested && top == "helpers" {
					out[rest] = true
				}
			case s.YAMLPath == "":
				for _, f := range s.Fields {
					out[f.Key] = true
				}
			default:
				out[top] = true
			}
		}
		return out
	}
	sec, _ := SectionByID(at[0])
	fields := sec.Fields
	for _, key := range at[1:] {
		fields = nestedFields(fields, key)
	}
	for _, f := range fields {
		out[f.Key] = true
	}
	return out
}

// nestedFields returns the fields of the object under key; for a one_of, the
// fields of its first object variant.
func nestedFields(fields []Field, key string) []Field {
	for _, f := range fields {
		if f.Key != key {
			continue
		}
		if len(f.Fields) > 0 {
			return f.Fields
		}
		for _, v := range f.Variants {
			if len(v.Fields) > 0 {
				return v.Fields
			}
		}
	}
	return nil
}

// --- field constructors ---

func stringField(key string) Field {
	return Field{Key: key, Type: FieldString, MaxLen: maxLenLine}
}

func textField(key string) Field {
	return Field{Key: key, Type: FieldText, MaxLen: maxLenText}
}

func boolField(key string) Field {
	return Field{Key: key, Type: FieldBool}
}

func stringListField(key string) Field {
	return Field{Key: key, Type: FieldStringList, MaxLen: maxLenLine}
}

func refField(key, section string) Field {
	return Field{Key: key, Type: FieldRef, RefTarget: section}
}

func refListField(key, section string) Field {
	return Field{Key: key, Type: FieldRefList, RefTarget: section}
}

func objectField(key string, fields []Field) Field {
	return Field{Key: key, Type: FieldObject, Fields: fields}
}

func objectListField(key string, fields []Field) Field {
	return Field{Key: key, Type: FieldObjectList, Fields: fields}
}

func oneOfField(key string, variants ...Field) Field {
	return Field{Key: key, Type: FieldOneOf, Variants: variants}
}

func intp(v int) *int { return &v }

// --- sections ---

func pathsFields() []Field {
	return []Field{
		stringField("root"), stringField("config_dir"), stringField("www"), stringField("log"), stringField("storage"), stringField("assets"),
	}
}

func corazaFields() []Field {
	def := DefaultCorazaConfig()
	return []Field{
		{Key: "crs_enabled", Type: FieldBool, Default: def.CRSEnabled},
		{Key: "request_body_access", Type: FieldBool, Default: def.RequestBodyAccess},
		{Key: "audit_log_parts", Type: FieldString, Default: def.AuditLogParts, MaxLen: maxLenLine},
		objectField("rotation", []Field{
			{Key: "max_size_mb", Type: FieldInt, Default: def.Rotation.MaxSizeMB, Min: intp(1)},
			{Key: "keep", Type: FieldInt, Default: def.Rotation.Keep, Min: intp(1)},
			{Key: "retain_days", Type: FieldInt, Default: def.Rotation.RetainDays, Min: intp(1)},
			{Key: "dir_mode", Type: FieldString, Default: def.Rotation.DirMode, MaxLen: maxLenLine},
		}),
		stringField("audit_log_relevant_status"),
		stringField("crs_version_pin"),
	}
}

func honeypotFields() []Field {
	def := DefaultHoneypotConfig()
	return []Field{
		{Key: "mode", Type: FieldEnum, Default: def.Mode, Enum: []string{"block", "observe"}},
		{Key: "trigger_path", Type: FieldString, Default: def.TriggerPath, MaxLen: maxLenLine},
		oneOfField("sites",
			Field{Key: "all", Type: FieldEnum, Enum: []string{"all"}},
			refListField("list", "sites"),
		),
		{Key: "ip_source", Type: FieldEnum, Default: def.IPSource, Enum: ipSources()},
		{Key: "ua_header", Type: FieldString, Default: def.UAHeader, MaxLen: maxLenLine},
		{Key: "retain_days", Type: FieldInt, Default: def.RetainDays, Min: intp(1)},
	}
}

func ipSources() []string { return []string{"remote_ip", "client_ip"} }

func caddyfileFields() []Field {
	// validateCaddyfile rejects reverse_proxy_template next to default_page or respond.
	const group = "main_site_response"
	return []Field{
		{Key: "import_folders", Type: FieldStringList, AdvisoryPattern: `^[a-zA-Z0-9_.-]+(\/\*)?$`, MaxLen: maxLenLine},
		refListField("filters_templates", "filters"),
		matchersTemplatesField(),
		refField("headers_template", "headers"),
		stringField("auto_https"),
		stringField("encode"),
		objectField("http", httpFields()),
		{Key: "respond", Type: FieldObject, ExclusiveGroup: group, Fields: respondFields()},
		tlsField(),
		stringField("response_matcher"),
		objectListField("rewrites", rewriteFields()),
		textField("custom_config"),
		stringField("custom_caddyfile"), // a path to a Caddyfile, relative to the config
		stringField("custom_caddyfile_asset_path"),
		objectField("log", logFields()),
		{Key: "default_page", Type: FieldString, MaxLen: maxLenLine, ExclusiveGroup: group},
		{Key: "reverse_proxy_template", Type: FieldRef, RefTarget: "reverse_proxy", ExclusiveGroup: group},
		errorField(),
		objectListField("handle", handleFields()),
		objectField("trusted_proxies", []Field{
			{Key: "ranges", Type: FieldStringList, Required: true, MaxLen: maxLenLine},
			{Key: "headers", Type: FieldStringList, Default: DefaultTrustedProxyHeaders(), MaxLen: maxLenLine},
			{Key: "strict", Type: FieldBool, Default: true},
		}),
	}
}

func filterFields() []Field {
	return []Field{
		{Key: "type", Type: FieldEnum, Required: true, Enum: []string{"blacklist", "whitelist"}},
		{Key: "kind", Type: FieldEnum, Required: true, Enum: []string{"ip", "ua"}},
		stringListField("list"),
		stringField("list_file"),
		oneOfField("source",
			Field{Key: "string", Type: FieldEnum, Enum: ipSources()},
			Field{Key: "list", Type: FieldStringList, Enum: ipSources()},
		),
	}
}

// clauseFields lists the matcher clause keys with the value shapes
// validateMatcherClause accepts. not nests the same clause set.
func clauseFields() []Field {
	return []Field{
		stringField("host"),
		stringField("path"),
		objectField("path_regexp", nil), // name to pattern
		stringField("query"),
		stringField("method"),
		objectField("header", nil),        // header name to value
		objectField("header_regexp", nil), // name to [field, pattern]
		{Key: "protocol", Type: FieldEnum, Enum: []string{"http", "https", "grpc"}},
		stringField("remote_ip"),
		stringField("client_ip"),
		stringField("status"),
		objectField("file", []Field{
			{Key: "try_files", Type: FieldStringList, Required: true, MaxLen: maxLenLine},
		}),
		{Key: "not", Type: FieldClauses},
		stringField("expression"),
		objectField("vars", nil),        // name to value
		objectField("vars_regexp", nil), // name to pattern
	}
}

func reverseProxyFields() []Field {
	return []Field{
		stringField("matcher"),
		{Key: "uri", Type: FieldString, Required: true, AdvisoryPattern: `^https?://\S+$`, MaxLen: maxLenURI},
		objectField("transport", []Field{
			{Key: "mode", Type: FieldEnum, Default: "http", Enum: []string{"http"}},
			boolField("tls_insecure_skip_verify"),
			stringField("tls_server_name"),
			textField("custom_config"),
		}),
		objectField("header_up", headerSetStripFields()),
		objectField("header_down", headerSetStripFields()),
		textField("custom_config"),
		matchersTemplatesField(),
		oneOfField("handle_response",
			objectField("object", handleResponseFields()),
			objectListField("list", handleResponseFields()),
		),
	}
}

func handleResponseFields() []Field {
	return []Field{
		{Key: "matcher", Type: FieldString, Required: true, MaxLen: maxLenLine},
		{Key: "error", Type: FieldObject, Required: true, Fields: []Field{
			stringField("message"),
			{Key: "status", Type: FieldInt, Required: true, Min: intp(100), Max: intp(599)},
		}},
	}
}

func siteFields() []Field {
	return []Field{
		{Key: "domains", Type: FieldOneOf, Required: true, Variants: []Field{stringField("string"), stringListField("list")}},
		{Key: "sitename", Type: FieldString, Required: true, MaxLen: maxLenName},
		{Key: "group", Type: FieldString, AdvisoryPattern: `^[A-Za-z0-9_-]*$`, MaxLen: maxLenName},
		boolField("enable"),
		objectField("http", httpFields()),
		objectField("respond", respondFields()),
		stringField("encode"),
		objectField("root", rootBlockFields()),
		refField("reverse_proxy_template", "reverse_proxy"),
		objectListField("handle", handleFields()),
		refField("headers_template", "headers"),
		refListField("filters_templates", "filters"),
		matchersTemplatesField(),
		tlsField(),
		stringField("response_matcher"),
		objectListField("rewrites", rewriteFields()),
		textField("custom_config"),
		objectField("log", logFields()),
		errorField(),
		stringField("ja4_upstream_header"),
		objectField("honeypot", []Field{stringField("ua_header")}),
	}
}

// --- objects shared by several sections ---

func headerSetStripFields() []Field {
	return []Field{
		{Key: "set", Type: FieldStringList, Pattern: headerSetPattern, MaxLen: maxLenLine},
		{Key: "strip", Type: FieldStringList, AdvisoryPattern: `^[A-Za-z0-9*-]+$`, MaxLen: maxLenLine},
	}
}

// matchersTemplatesField is a glob over matcher names or a list of names.
func matchersTemplatesField() Field {
	return oneOfField("matchers_templates", stringField("glob"), refListField("list", "matchers"))
}

// tlsField accepts only the string internal or the boolean false (validateTLS).
func tlsField() Field {
	return oneOfField("tls",
		Field{Key: "internal", Type: FieldEnum, Enum: []string{"internal"}},
		Field{Key: "disabled", Type: FieldBool, Enum: []string{"false"}},
	)
}

func handleFields() []Field {
	return []Field{
		{Key: "mode", Type: FieldEnum, Default: "none", Enum: []string{"none", "path", "errors"}},
		oneOfField("matcher", stringField("string"), Field{Key: "int", Type: FieldInt}),
		objectField("root", rootBlockFields()),
		refField("reverse_proxy_template", "reverse_proxy"),
		objectListField("rewrites", rewriteFields()),
		objectField("respond", respondFields()),
		textField("custom_config"),
		matchersTemplatesField(),
		refField("headers_template", "headers"),
		errorField(),
	}
}

func rootBlockFields() []Field {
	return []Field{
		stringField("matcher"),
		{Key: "path", Type: FieldString, Required: true, MaxLen: maxLenLine},
		boolField("file_server"),
		objectListField("rewrites", rewriteFields()),
		textField("custom_config"),
		errorField(),
	}
}

func rewriteFields() []Field {
	return []Field{
		stringField("matcher"),
		{Key: "rewrite_to", Type: FieldString, Required: true, MaxLen: maxLenLine},
	}
}

func httpFields() []Field {
	return []Field{
		boolField("http"),
		boolField("https"),
		{Key: "http_port", Type: FieldInt, Min: intp(1), Max: intp(65535)},
		{Key: "https_port", Type: FieldInt, Min: intp(1), Max: intp(65535)},
	}
}

func respondFields() []Field {
	return []Field{
		stringField("body"),
		{Key: "code", Type: FieldInt, Min: intp(100), Max: intp(599)},
	}
}

func logFields() []Field {
	return []Field{
		stringField("logger_name"),
		stringListField("hostnames"),
		boolField("no_hostname"),
		stringField("output"),
		boolField("auto"),
		stringField("format"),
		stringField("level"),
		stringListField("include"),
		stringListField("exclude"),
		textField("custom_config"),
	}
}

// errorField is one error object or a list of them.
func errorField() Field {
	return oneOfField("error", objectField("object", errorFields()), objectListField("list", errorFields()))
}

func errorFields() []Field {
	return []Field{
		stringField("message"),
		{Key: "status", Type: FieldInt, Required: true, Min: intp(100), Max: intp(599)},
		stringField("matcher"),
	}
}
