// Command codegen generates Terraform Framework bindings from provider.yaml.
package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/template"

	"golang.org/x/tools/imports"
	"gopkg.in/yaml.v3"
)

//go:embed templates/*.tmpl
var templates embed.FS

type specification struct {
	Resources   map[string]resourceSpec   `yaml:"resources"`
	DataSources map[string]dataSourceSpec `yaml:"data_sources"`
}

type resourceSpec struct {
	ResponseType string `yaml:"response_type"`
	Scope        string
	Description  string
	Operations   operations
	RequestHook  string `yaml:"request_hook"`
	Attributes   []attribute
}

type operations struct {
	Create, Read, Update, Delete string
	ReadCollection               bool `yaml:"read_collection"`
}

type dataSourceSpec struct {
	ResponseType   string `yaml:"response_type"`
	Scope          string `yaml:"scope"`
	ReadCollection bool   `yaml:"read_collection"`
	NameLookup     string `yaml:"name_lookup"`
	Description    string
	Read           string
	Attributes     []attribute
}

type attribute struct {
	Name, Type, Mode, Description, API, Send, Read string
	ReadField                                      string `yaml:"read_field"`
	Go                                             string `yaml:"-"`
	CreateNullable, UpdateNullable                 bool   `yaml:"-"`
	Replace                                        bool
	Sensitive                                      bool
	PreserveKnown                                  bool `yaml:"preserve_known"`
	UseStateForUnknown                             bool `yaml:"use_state_for_unknown"`
	Default                                        any
}

type operation struct {
	Path     string
	Method   string
	Body     map[string]any
	Data     map[string]any
	DataType string
	Envelope bool
	Query    bool
}

type apiSpec struct {
	Paths      map[string]map[string]map[string]any `json:"paths"`
	Components struct {
		Schemas map[string]map[string]any `json:"schemas"`
	} `json:"components"`
}

type templateData struct {
	Name, Go, Package, Variable, Label, ResponseType, Description, RequestHook string
	Operations                                                                 operations
	Attributes                                                                 []attribute
	ID                                                                         attribute
	Scope                                                                      attribute
	StringDefault, BoolDefault, Int64Default, StringPlanModifier               bool
	CreateEnvelope, ReadEnvelope, UpdateEnvelope, DeleteQuery                  bool
	NameLookup                                                                 bool
}

type registrationEntry struct {
	Package, Go string
}

func main() {
	config := flag.String("config", "internal/cmd/codegen/provider.yaml", "YAML provider mappings")
	spec := flag.String("spec", "internal/client/openapi.json", "OpenAPI document")
	output := flag.String("out", "internal/provider", "generated Go directory")
	check := flag.Bool("check", false, "check generated files without writing")
	flag.Parse()
	if err := generate(*config, *spec, *output, *check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(configPath, specPath, output string, check bool) error {
	config, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	var spec specification
	decoder := yaml.NewDecoder(bytes.NewReader(config))
	decoder.KnownFields(true)
	if err := decoder.Decode(&spec); err != nil {
		return fmt.Errorf("read %s: %w", configPath, err)
	}
	api, err := readAPI(specPath)
	if err != nil {
		return err
	}
	files := make(map[string][]byte)
	var resources, dataSources []registrationEntry
	packages := make(map[string]string)
	addPackage := func(data templateData) error {
		if previous, ok := packages[data.Package]; ok && previous != data.Name {
			return fmt.Errorf("%s and %s use the same Go package %s", previous, data.Name, data.Package)
		}
		packages[data.Package] = data.Name
		return nil
	}
	for _, name := range sortedKeys(spec.Resources) {
		resource := spec.Resources[name]
		data, err := resourceData(name, resource, api)
		if err != nil {
			return fmt.Errorf("resource %s: %w", name, err)
		}
		if err := addPackage(data); err != nil {
			return err
		}
		content, err := render("resource.go.tmpl", filepath.Join(output, data.Package, "resource_gen.go"), data)
		if err != nil {
			return fmt.Errorf("resource %s: %w", name, err)
		}
		files[filepath.Join(data.Package, "resource_gen.go")] = content
		resources = append(resources, registrationEntry{data.Package, data.Go})
	}
	for _, name := range sortedKeys(spec.DataSources) {
		source := spec.DataSources[name]
		data, err := dataSourceData(name, source, api)
		if err != nil {
			return fmt.Errorf("data source %s: %w", name, err)
		}
		if err := addPackage(data); err != nil {
			return err
		}
		content, err := render("data_source.go.tmpl", filepath.Join(output, data.Package, "data_source_gen.go"), data)
		if err != nil {
			return fmt.Errorf("data source %s: %w", name, err)
		}
		files[filepath.Join(data.Package, "data_source_gen.go")] = content
		dataSources = append(dataSources, registrationEntry{data.Package, data.Go})
	}
	content, err := render("registration.go.tmpl", filepath.Join(output, "registration_gen.go"), struct {
		Packages               []string
		Resources, DataSources []registrationEntry
	}{sortedKeys(packages), resources, dataSources})
	if err != nil {
		return err
	}
	files["registration_gen.go"] = content
	for _, name := range sortedKeys(files) {
		path := filepath.Join(output, name)
		if check {
			current, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(current, files[name]) {
				return fmt.Errorf("%s is missing or stale, run go generate ./... to regenerate", path)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(path, files[name], 0644); err != nil {
			return err
		}
	}
	return filepath.WalkDir(output, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		name := entry.Name()
		owned := name == "resource_gen.go" || name == "data_source_gen.go" ||
			strings.HasSuffix(name, "_resource_gen.go") || strings.HasSuffix(name, "_data_source_gen.go")
		relative, err := filepath.Rel(output, path)
		if err != nil {
			return err
		}
		if !owned || files[relative] != nil {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.HasPrefix(content, []byte("// Code generated by internal/cmd/codegen. DO NOT EDIT.")) &&
			!bytes.HasPrefix(content, []byte("// Code generated by cmd/codegen. DO NOT EDIT.")) &&
			!bytes.HasPrefix(content, []byte("// Code generated by internal/codegen. DO NOT EDIT.")) {
			return nil
		}
		if check {
			return fmt.Errorf("%s is obsolete, run go generate ./... to regenerate", path)
		}
		return os.Remove(path)
	})
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func readAPI(path string) (*apiSpec, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var spec apiSpec
	if err := json.Unmarshal(content, &spec); err != nil {
		return nil, err
	}
	return &spec, nil
}

func object(value any) map[string]any {
	result, _ := value.(map[string]any)
	return result
}

func (a *apiSpec) resolve(schema map[string]any) map[string]any {
	ref, _ := schema["$ref"].(string)
	if name, ok := strings.CutPrefix(ref, "#/components/schemas/"); ok {
		return a.Components.Schemas[name]
	}
	return schema
}

func (a *apiSpec) operation(id string, methods ...string) (operation, error) {
	for _, path := range sortedKeys(a.Paths) {
		for _, method := range sortedKeys(a.Paths[path]) {
			raw := a.Paths[path][method]
			if raw["operationId"] != id {
				continue
			}
			valid := false
			for _, allowed := range methods {
				valid = valid || method == allowed
			}
			if !valid {
				return operation{}, fmt.Errorf("operation %s uses unexpected method %s", id, method)
			}
			body := object(object(object(raw["requestBody"])["content"])["application/json"])
			response := object(object(object(raw["responses"])["200"])["content"])
			responseSchema := object(object(response["application/json"])["schema"])
			envelope := a.resolve(responseSchema)
			data := object(object(envelope["properties"])["data"])
			isEnvelope := data != nil
			if !isEnvelope {
				data = responseSchema
			}
			dataType, _ := data["$ref"].(string)
			if dataType == "" {
				dataType, _ = object(data["items"])["$ref"].(string)
			}
			query := false
			parameters, _ := raw["parameters"].([]any)
			for _, parameter := range parameters {
				query = query || object(parameter)["in"] == "query"
			}
			return operation{Path: path, Method: method, Body: a.resolve(object(body["schema"])), Data: a.resolve(data), DataType: strings.TrimPrefix(dataType, "#/components/schemas/"), Envelope: isEnvelope, Query: query}, nil
		}
	}
	return operation{}, fmt.Errorf("unknown operation %q", id)
}

func identifier(value string) bool {
	return token.IsIdentifier(value) && !token.Lookup(value).IsKeyword()
}

func upperFirst(value string) string {
	if value == "" {
		return ""
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

func goName(name string) string {
	initialisms := map[string]string{
		"api": "API", "gitops": "GitOps", "http": "HTTP", "https": "HTTPS", "id": "ID",
		"ip": "IP", "json": "JSON", "ssh": "SSH", "tls": "TLS",
		"ui": "UI", "uri": "URI", "url": "URL", "uuid": "UUID", "xml": "XML",
	}
	parts := strings.Split(name, "_")
	for i, part := range parts {
		if initialism, ok := initialisms[part]; ok {
			parts[i] = initialism
		} else {
			parts[i] = upperFirst(part)
		}
	}
	return strings.Join(parts, "")
}

func apiName(name string) string {
	parts := strings.Split(name, "_")
	for i := 1; i < len(parts); i++ {
		parts[i] = upperFirst(parts[i])
	}
	return strings.Join(parts, "")
}

func baseData(name, response, description string, attrs []attribute) (templateData, error) {
	goType := goName(name)
	if response == "" {
		response = goType
	}
	d := templateData{
		Name: name, Go: goType, Package: name,
		ResponseType: response, Description: description,
		Attributes: append([]attribute(nil), attrs...),
	}
	if !identifier(name) || !identifier(goType) || !identifier(response) ||
		!identifier(d.Package) || d.Package != strings.ToLower(d.Package) {
		return d, fmt.Errorf("invalid name or response type")
	}
	if d.Package == "shared" || d.Package == "internal" {
		return d, fmt.Errorf("package name %q is reserved", d.Package)
	}
	d.Variable = strings.ToLower(goType[:1]) + goType[1:]
	parts := strings.Split(name, "_")
	for i, part := range parts {
		if part != "" {
			parts[i] = strings.ToUpper(part[:1]) + part[1:]
			if part == "gitops" {
				parts[i] = "GitOps"
			}
		}
	}
	d.Label = strings.Join(parts, " ")
	seen := make(map[string]bool)
	goFields := make(map[string]bool)
	for i := range d.Attributes {
		attr := &d.Attributes[i]
		attr.Go = goName(attr.Name)
		if attr.API == "" && (attr.Read != "" || attr.Send != "" || attr.Mode == "write_only") {
			attr.API = apiName(attr.Name)
		}
		if attr.Read != "" && attr.ReadField == "" {
			attr.ReadField = upperFirst(attr.API)
		}
		if !identifier(attr.Name) || !identifier(attr.Go) || seen[attr.Name] || goFields[attr.Go] {
			return d, fmt.Errorf("invalid or duplicate attribute %q", attr.Name)
		}
		seen[attr.Name] = true
		goFields[attr.Go] = true
		switch attr.Type {
		case "string", "bool", "int64", "string_list":
		default:
			return d, fmt.Errorf("%s: unsupported type %q", attr.Name, attr.Type)
		}
		switch attr.Mode {
		case "required", "optional", "computed", "optional_computed":
		case "write_only":
			if attr.Type != "string" || attr.Read != "" {
				return d, fmt.Errorf("%s: write-only attributes must be strings without a read mapping", attr.Name)
			}
		default:
			return d, fmt.Errorf("%s: invalid mode %q", attr.Name, attr.Mode)
		}
		if attr.Read != "" && (!identifier(attr.ReadField) || !validReadKind(attr.Type, attr.Read)) {
			return d, fmt.Errorf("%s: invalid read mapping", attr.Name)
		}
		if attr.Read == "" && attr.ReadField != "" {
			return d, fmt.Errorf("%s: read_field requires a read mapping", attr.Name)
		}
		if attr.Replace && attr.Type != "string" {
			return d, fmt.Errorf("%s: replace is supported for strings only", attr.Name)
		}
		if attr.UseStateForUnknown && (attr.Type != "string" || (attr.Mode != "computed" && attr.Mode != "optional_computed")) {
			return d, fmt.Errorf("%s: use_state_for_unknown requires a computed string", attr.Name)
		}
		if attr.PreserveKnown && (attr.Type != "string" || attr.Mode != "optional_computed" || !attr.Sensitive || attr.Read != "string_ptr" || attr.Send != "both") {
			return d, fmt.Errorf("%s: preserve_known requires a sensitive optional/computed string with string_ptr read and both send", attr.Name)
		}
		if attr.Name == "id" {
			d.ID = *attr
		}
		if attr.Default != nil {
			if attr.Mode != "optional_computed" {
				return d, fmt.Errorf("%s: defaults require optional_computed", attr.Name)
			}
			switch attr.Type {
			case "string":
				if _, ok := attr.Default.(string); !ok {
					return d, fmt.Errorf("%s: expected string default", attr.Name)
				}
				d.StringDefault = true
			case "bool":
				if _, ok := attr.Default.(bool); !ok {
					return d, fmt.Errorf("%s: expected bool default", attr.Name)
				}
				d.BoolDefault = true
			case "int64":
				if _, ok := attr.Default.(int); !ok {
					return d, fmt.Errorf("%s: expected integer default", attr.Name)
				}
				d.Int64Default = true
			default:
				return d, fmt.Errorf("%s: defaults are not supported for %s", attr.Name, attr.Type)
			}
		}
		d.StringPlanModifier = d.StringPlanModifier || attr.Replace || attr.UseStateForUnknown
	}
	if d.ID.Read == "" || d.ID.Type != "string" || (d.ID.Read != "string" && d.ID.Read != "string_ptr") {
		return d, fmt.Errorf("a string id with a read mapping is required")
	}
	return d, nil
}

func validReadKind(typ, kind string) bool {
	switch kind {
	case "string", "string_ptr", "nullable_string", "nullable_id":
		return typ == "string"
	case "bool", "bool_ptr":
		return typ == "bool"
	case "int64", "int64_ptr":
		return typ == "int64"
	case "nullable_string_list":
		return typ == "string_list"
	}
	return false
}

func validateMappings(d templateData, operations []operation, read operation) error {
	for index := range d.Attributes {
		attr := d.Attributes[index]
		if attr.Read != "" && attr.API == "" {
			return fmt.Errorf("%s: read mapping requires an API field", attr.Name)
		}
		if attr.Read != "" && object(read.Data["properties"])[attr.API] == nil {
			return fmt.Errorf("%s: read response has no field %q", attr.Name, attr.API)
		}
		if attr.Send != "" && (attr.API == "" || attr.Mode == "computed" || attr.Mode == "write_only") {
			return fmt.Errorf("%s: send requires an API field and a writable attribute", attr.Name)
		}
		for i, op := range operations {
			if attr.Send != "" {
				property := object(object(op.Body["properties"])[attr.API])
				nullable := isNullable(property)
				switch i {
				case 0:
					d.Attributes[index].CreateNullable = nullable
				case 1:
					d.Attributes[index].UpdateNullable = nullable
				}
			}
			if attr.Read != "" {
				properties := object(op.Data["properties"])
				if properties != nil && properties[attr.API] == nil {
					return fmt.Errorf("%s: response has no field %q", attr.Name, attr.API)
				}
			}
			if (attr.Send == "both" || attr.Send == "create" && i == 0 || attr.Send == "update" && i == 1) &&
				object(op.Body["properties"])[attr.API] == nil {
				return fmt.Errorf("%s: request has no field %q", attr.Name, attr.API)
			}
		}
		if attr.Send != "" && attr.Send != "both" && attr.Send != "create" && attr.Send != "update" {
			return fmt.Errorf("%s: invalid send policy %q", attr.Name, attr.Send)
		}
	}
	return nil
}

func isNullable(property map[string]any) bool {
	if nullable, _ := property["nullable"].(bool); nullable {
		return true
	}
	if types, ok := property["type"].([]any); ok {
		for _, typ := range types {
			if typ == "null" {
				return true
			}
		}
	}
	return false
}

func resourceData(name string, spec resourceSpec, api *apiSpec) (templateData, error) {
	d, err := baseData(name, spec.ResponseType, spec.Description, spec.Attributes)
	if err != nil {
		return d, err
	}
	if spec.RequestHook != "" && !identifier(spec.RequestHook) {
		return d, fmt.Errorf("invalid request hook")
	}
	d.Operations, d.RequestHook = spec.Operations, spec.RequestHook
	create, err := api.operation(spec.Operations.Create, "post")
	if err != nil {
		return d, err
	}
	update, err := api.operation(spec.Operations.Update, "patch", "put")
	if err != nil {
		return d, err
	}
	read, err := api.operation(spec.Operations.Read, "get")
	if err != nil {
		return d, err
	}
	if spec.Operations.ReadCollection {
		read.Data = api.resolve(object(read.Data["items"]))
	}
	deleteOp, err := api.operation(spec.Operations.Delete, "delete")
	if err != nil {
		return d, err
	}
	if spec.Scope != "" {
		for _, attr := range d.Attributes {
			if attr.Name == spec.Scope {
				d.Scope = attr
			}
		}
		if d.Scope.Name == "" || d.Scope.Mode != "required" || d.Scope.Type != "string" ||
			!d.Scope.Replace || d.Scope.Read == "" || d.Scope.Send != "" {
			return d, fmt.Errorf("scope must be a required, replacement string with a read mapping and no send mapping")
		}
		if strings.Count(create.Path, "{") != 1 {
			return d, fmt.Errorf("scoped create must have one path parameter")
		}
		for _, op := range []operation{read, update, deleteOp} {
			suffix, ok := strings.CutPrefix(op.Path, create.Path+"/{")
			if !ok || !strings.HasSuffix(suffix, "}") || strings.ContainsAny(strings.TrimSuffix(suffix, "}"), "{}/") {
				return d, fmt.Errorf("scoped operation path %q must extend the create path with an ID", op.Path)
			}
		}
	}
	d.CreateEnvelope, d.ReadEnvelope, d.UpdateEnvelope, d.DeleteQuery = create.Envelope, read.Envelope, update.Envelope, deleteOp.Query
	for _, op := range []operation{create, update, read} {
		if op.Data["properties"] == nil || op.DataType != d.ResponseType {
			return d, fmt.Errorf("expected %s response data, got %q", d.ResponseType, op.DataType)
		}
	}
	if err := validateMappings(d, []operation{create, update}, read); err != nil {
		return d, err
	}
	for _, attr := range d.Attributes {
		if attr.Mode == "write_only" {
			if spec.RequestHook == "" || object(create.Body["properties"])[attr.API] == nil || object(update.Body["properties"])[attr.API] == nil {
				return d, fmt.Errorf("%s: write-only attributes require a request hook and request fields", attr.Name)
			}
		}
	}
	return d, nil
}

func dataSourceData(name string, spec dataSourceSpec, api *apiSpec) (templateData, error) {
	d, err := baseData(name, spec.ResponseType, spec.Description, spec.Attributes)
	if err != nil {
		return d, err
	}
	if spec.NameLookup == "" && d.ID.Mode != "required" {
		return d, fmt.Errorf("data source id must be required")
	}
	if spec.NameLookup != "" {
		if d.ID.Mode != "optional_computed" || spec.Scope != "" {
			return d, fmt.Errorf("name lookups require an optional/computed id and cannot use a scope")
		}
		var nameAttr attribute
		for _, attr := range d.Attributes {
			if attr.Name == "name" {
				nameAttr = attr
			}
		}
		if nameAttr.Type != "string" || nameAttr.Mode != "optional_computed" || nameAttr.Read == "" {
			return d, fmt.Errorf("name lookups require an optional/computed string name with a read mapping")
		}
		list, err := api.operation(spec.NameLookup, "get")
		if err != nil {
			return d, err
		}
		if !list.Envelope || strings.Contains(list.Path, "{") || list.DataType != d.ResponseType || api.resolve(object(list.Data["items"]))["properties"] == nil {
			return d, fmt.Errorf("name lookup must list %s without path parameters", d.ResponseType)
		}
		d.NameLookup = true
	}
	read, err := api.operation(spec.Read, "get")
	if err != nil {
		return d, err
	}
	if spec.ReadCollection {
		if !read.Envelope || spec.Scope != "" || strings.Contains(read.Path, "{") {
			return d, fmt.Errorf("collection reads require an envelope and cannot have a scope or path parameters")
		}
		read.Data = api.resolve(object(read.Data["items"]))
	}
	if spec.Scope != "" {
		for _, attr := range d.Attributes {
			if attr.Name == spec.Scope {
				d.Scope = attr
			}
		}
		if d.Scope.Name == "" || d.Scope.Mode != "required" || d.Scope.Type != "string" || d.Scope.Name == "id" {
			return d, fmt.Errorf("scope must be a required string attribute other than id")
		}
	}
	expectedParams := 1
	if spec.ReadCollection {
		expectedParams = 0
	} else if spec.Scope != "" {
		expectedParams = 2
	}
	if strings.Count(read.Path, "{") != expectedParams {
		return d, fmt.Errorf("read path %q must have %d path parameters", read.Path, expectedParams)
	}
	if read.Data["properties"] == nil || read.DataType != d.ResponseType {
		return d, fmt.Errorf("expected %s response data, got %q", d.ResponseType, read.DataType)
	}
	for _, attr := range d.Attributes {
		if attr.UseStateForUnknown {
			return d, fmt.Errorf("%s: use_state_for_unknown is only supported for resources", attr.Name)
		}
		if attr.Name != "id" && attr.Name != spec.Scope && (!d.NameLookup || attr.Name != "name") && attr.Mode != "computed" {
			return d, fmt.Errorf("%s: data source attributes other than id and scope must be computed", attr.Name)
		}
		if attr.Name != spec.Scope && attr.Read == "" {
			return d, fmt.Errorf("%s: data source attributes require a read mapping", attr.Name)
		}
	}
	d.Operations.Read = spec.Read
	d.Operations.ReadCollection = spec.ReadCollection
	d.ReadEnvelope = read.Envelope
	return d, validateMappings(d, nil, read)
}

func schemaAttribute(attr attribute, dataSource bool) string {
	kind := map[string]string{"string": "String", "bool": "Bool", "int64": "Int64", "string_list": "List"}[attr.Type]
	var b strings.Builder
	fmt.Fprintf(&b, "schema.%sAttribute{MarkdownDescription: %s,", kind, strconv.Quote(attr.Description))
	if attr.Type == "string_list" {
		b.WriteString("ElementType: types.StringType,")
	}
	if attr.Sensitive {
		b.WriteString("Sensitive: true,")
	}
	switch attr.Mode {
	case "required":
		b.WriteString("Required: true,")
	case "optional":
		b.WriteString("Optional: true,")
	case "computed":
		b.WriteString("Computed: true,")
	case "optional_computed":
		b.WriteString("Optional: true, Computed: true,")
	case "write_only":
		b.WriteString("Optional: true, Sensitive: true, WriteOnly: true,")
	}
	if attr.Default != nil && !dataSource {
		fmt.Fprintf(&b, "Default: %sdefault.Static%s(%#v),", attr.Type, kind, attr.Default)
	}
	if attr.Replace || attr.UseStateForUnknown {
		b.WriteString("PlanModifiers: []planmodifier.String{")
		if attr.Replace {
			if attr.Mode == "optional_computed" {
				b.WriteString("stringplanmodifier.RequiresReplaceIfConfigured(),")
			} else {
				b.WriteString("stringplanmodifier.RequiresReplace(),")
			}
		}
		if attr.UseStateForUnknown {
			b.WriteString("stringplanmodifier.UseStateForUnknown(),")
		}
		b.WriteString("},")
	}
	b.WriteString("}")
	return b.String()
}

func readAssignment(attr attribute) string {
	field := "remote." + attr.ReadField
	target := "m." + attr.Go
	if attr.PreserveKnown {
		return fmt.Sprintf("if %s != nil { %s = types.StringValue(string(*%s)) } else if %s.IsNull() || %s.IsUnknown() { %s = types.StringValue(\"\") }", field, target, field, target, target, target)
	}
	switch attr.Read {
	case "string":
		return fmt.Sprintf("%s = types.StringValue(string(%s))", target, field)
	case "string_ptr":
		return fmt.Sprintf("%s = types.StringValue(\"\"); if %s != nil { %s = types.StringValue(string(*%s)) }", target, field, target, field)
	case "nullable_string":
		return fmt.Sprintf("%s = types.StringNull(); if %s != nil { %s = types.StringValue(*%s) }", target, field, target, field)
	case "nullable_id":
		return fmt.Sprintf("%s = types.StringNull(); if value := %s.GetOrEmpty(); value != \"\" { %s = types.StringValue(value) }", target, field, target)
	case "bool":
		return fmt.Sprintf("%s = types.BoolValue(%s)", target, field)
	case "bool_ptr":
		return fmt.Sprintf("%s = types.BoolValue(%s != nil && *%s)", target, field, field)
	case "int64":
		return fmt.Sprintf("%s = types.Int64Value(%s)", target, field)
	case "int64_ptr":
		return fmt.Sprintf("%s = types.Int64Value(0); if %s != nil { %s = types.Int64Value(*%s) }", target, field, target, field)
	case "nullable_string_list":
		return fmt.Sprintf("%s = shared.StringListValue(%s.GetOrEmpty())", target, field)
	}
	return ""
}

func render(name, filename string, data any) ([]byte, error) {
	t, err := template.New(name).Funcs(template.FuncMap{
		"quote":  strconv.Quote,
		"lower":  strings.ToLower,
		"method": func(s string) string { return goName(strings.ReplaceAll(s, "-", "_")) },
		"responseData": func(envelope bool) string {
			if envelope {
				return "result.JSON200.Data"
			}
			return "(*result.JSON200)"
		},
		"apiField":   func(a attribute) string { return upperFirst(a.API) },
		"schemaAttr": schemaAttribute,
		"readAssign": readAssignment,
		"tfType": func(s string) string {
			if s == "string_list" {
				return "List"
			}
			return strings.ToUpper(s[:1]) + s[1:]
		},
		"value": func(a attribute) string {
			return map[string]string{"string": "ValueString()", "bool": "ValueBool()", "int64": "ValueInt64()"}[a.Type]
		},
		"hasDefault":   func(a attribute) bool { return a.Default != nil },
		"defaultValue": func(a attribute) string { return fmt.Sprintf("%#v", a.Default) },
		"invalidID": func(a attribute, value string) string {
			field := value + "." + a.ReadField
			if a.Read == "string_ptr" {
				return field + " == nil || *" + field + " == \"\""
			}
			return field + " == \"\""
		},
		"matchesID": func(a attribute, value, id string) string {
			field := value + "." + a.ReadField
			if a.Read == "string_ptr" {
				return field + " != nil && *" + field + " == " + id
			}
			return field + " == " + id
		},
	}).ParseFS(templates, "templates/"+name)
	if err != nil {
		return nil, err
	}
	var result bytes.Buffer
	if err := t.Execute(&result, data); err != nil {
		return nil, err
	}
	formatted, err := imports.Process(filename, result.Bytes(), nil)
	if err != nil {
		return nil, fmt.Errorf("process imports for %s: %w\n%s", name, err, result.String())
	}
	return formatted, nil
}
