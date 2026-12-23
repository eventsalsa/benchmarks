package consultation

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"testing"
)

func generatedOperationNames(t *testing.T, path string) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse generated operations: %v", err)
	}
	var operations []string
	for _, decl := range file.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok || genDecl.Tok != token.CONST {
			continue
		}
		for _, spec := range genDecl.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			typeIdent, ok := valueSpec.Type.(*ast.Ident)
			if !ok || typeIdent.Name != "OperationName" {
				continue
			}
			for _, value := range valueSpec.Values {
				lit, ok := value.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				name, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatalf("unquote operation %q: %v", lit.Value, err)
				}
				operations = append(operations, name)
			}
		}
	}
	if len(operations) == 0 {
		t.Fatal("no generated operations discovered")
	}
	return operations
}

func TestOperationRolesCoverGeneratedOperations(t *testing.T) {
	generated := generatedOperationNames(t, "ogen/oas_operations_gen.go")
	classified := make(map[string]string, len(generated))
	for operation, role := range staffOperationRoles {
		if role == "" {
			t.Fatalf("staff operation %q has empty role", operation)
		}
		if _, duplicate := classified[operation]; duplicate {
			t.Fatalf("operation %q classified more than once", operation)
		}
		classified[operation] = "staff:" + string(role)
	}
	for operation, classification := range nonStaffOperations {
		if classification == "" {
			t.Fatalf("non-staff operation %q has empty classification", operation)
		}
		if _, duplicate := classified[operation]; duplicate {
			t.Fatalf("operation %q classified more than once", operation)
		}
		classified[operation] = classification
	}
	for _, operation := range generated {
		if _, ok := classified[operation]; !ok {
			t.Fatalf("generated operation %q has no explicit staff or public/kiosk classification", operation)
		}
	}
	if len(classified) != len(generated) {
		t.Fatalf("classified %d operations, generated list has %d", len(classified), len(generated))
	}
}
