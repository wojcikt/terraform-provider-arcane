package main

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDataSourceMappings(t *testing.T) {
	api, err := readAPI("../../client/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	id := attribute{Name: "id", Type: "string", Mode: "required", Read: "string_ptr"}
	scope := attribute{Name: "environment_id", Type: "string", Mode: "required"}
	credentialID := attribute{Name: "id", Type: "string", Mode: "required", Read: "string"}
	lookupID := attribute{Name: "id", Type: "string", Mode: "optional_computed", Read: "string_ptr"}
	lookupName := attribute{Name: "name", Type: "string", Mode: "optional_computed", Read: "string_ptr"}
	credentialLookupID := attribute{Name: "id", Type: "string", Mode: "optional_computed", Read: "string"}
	credentialLookupName := attribute{Name: "name", Type: "string", Mode: "optional_computed", Read: "string"}
	tests := []struct {
		name string
		spec dataSourceSpec
		err  string
	}{
		{name: "direct", spec: dataSourceSpec{ResponseType: "GitRepository", Read: "getGitRepository", Attributes: []attribute{id}}},
		{name: "scoped", spec: dataSourceSpec{ResponseType: "GitOpsSync", Read: "getGitOpsSync", Scope: "environment_id", Attributes: []attribute{id, scope}}},
		{name: "collection", spec: dataSourceSpec{ResponseType: "GitCredential", Read: "listGitCredentials", ReadCollection: true, Attributes: []attribute{credentialID}}},
		{name: "missing scope", spec: dataSourceSpec{ResponseType: "GitOpsSync", Read: "getGitOpsSync", Attributes: []attribute{id}}, err: "path parameters"},
		{name: "unknown scope", spec: dataSourceSpec{ResponseType: "GitOpsSync", Read: "getGitOpsSync", Scope: "missing", Attributes: []attribute{id}}, err: "scope must be"},
		{name: "collection with path", spec: dataSourceSpec{ResponseType: "GitRepository", Read: "getGitRepository", ReadCollection: true, Attributes: []attribute{id}}, err: "collection reads"},
		{name: "unmapped output", spec: dataSourceSpec{ResponseType: "GitRepository", Read: "getGitRepository", Attributes: []attribute{id, {Name: "name", Type: "string", Mode: "computed"}}}, err: "require a read mapping"},
		{name: "credential name lookup", spec: dataSourceSpec{ResponseType: "GitCredential", Read: "listGitCredentials", ReadCollection: true, NameLookup: "listGitCredentials", Attributes: []attribute{credentialLookupID, credentialLookupName}}},
		{name: "S3 name lookup", spec: dataSourceSpec{ResponseType: "S3Destination", Read: "get-s3-destination", NameLookup: "list-s3-destinations", Attributes: []attribute{lookupID, lookupName}}},
		{name: "name lookup with required ID", spec: dataSourceSpec{ResponseType: "S3Destination", Read: "get-s3-destination", NameLookup: "list-s3-destinations", Attributes: []attribute{id, lookupName}}, err: "optional/computed id"},
		{name: "name lookup with computed name", spec: dataSourceSpec{ResponseType: "S3Destination", Read: "get-s3-destination", NameLookup: "list-s3-destinations", Attributes: []attribute{lookupID, {Name: "name", Type: "string", Mode: "computed", Read: "string_ptr"}}}, err: "optional/computed string name"},
		{name: "name lookup with wrong list", spec: dataSourceSpec{ResponseType: "S3Destination", Read: "get-s3-destination", NameLookup: "listGitCredentials", Attributes: []attribute{lookupID, lookupName}}, err: "must list S3Destination"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := dataSourceData("example", test.spec, api)
			if test.err == "" && err != nil {
				t.Fatal(err)
			}
			if test.err != "" && (err == nil || !strings.Contains(err.Error(), test.err)) {
				t.Fatalf("error = %v, want %q", err, test.err)
			}
		})
	}
}

func TestRenderCleansImports(t *testing.T) {
	data := templateData{
		Package: "example", Go: "Example", Variable: "example", ResponseType: "Example",
		ID:         attribute{Name: "id", Go: "ID", Read: "string_ptr", ReadField: "Id"},
		Operations: operations{Create: "createExample", Read: "getExample", Update: "updateExample", Delete: "deleteExample"},
	}
	for _, scoped := range []bool{false, true} {
		t.Run(strconv.FormatBool(scoped), func(t *testing.T) {
			if scoped {
				data.Scope = attribute{Name: "environment_id", Go: "EnvironmentID", Read: "string_ptr", ReadField: "EnvironmentId"}
			}
			filename := filepath.Join(t.TempDir(), "example", "resource_gen.go")
			source, err := render("resource.go.tmpl", filename, data)
			if err != nil {
				t.Fatal(err)
			}
			file, err := parser.ParseFile(token.NewFileSet(), filename, source, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			imports := make(map[string]bool)
			for _, spec := range file.Imports {
				path, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					t.Fatal(err)
				}
				imports[path] = true
			}
			if imports["strings"] != scoped {
				t.Errorf("strings import = %t, scoped = %t", imports["strings"], scoped)
			}
			for _, path := range []string{
				"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault",
				"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default",
				"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault",
				"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier",
				"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier",
			} {
				if imports[path] {
					t.Errorf("unused import retained: %s", path)
				}
			}
		})
	}
}
