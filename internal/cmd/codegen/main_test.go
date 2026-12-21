package main

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"testing"
)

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
