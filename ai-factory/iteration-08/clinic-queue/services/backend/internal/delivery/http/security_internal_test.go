package http

import (
	"os"
	"regexp"
	"testing"

	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

func TestOperationRolesCoversEveryGeneratedOperation(t *testing.T) {
	source, err := os.ReadFile("ogenapi/oas_operations_gen.go")
	if err != nil {
		t.Fatalf("read generated operations: %v", err)
	}
	pattern := regexp.MustCompile(`OperationName\s*=\s*"([^"]+)"`)
	matches := pattern.FindAllStringSubmatch(string(source), -1)
	if len(matches) == 0 {
		t.Fatal("no generated operations found")
	}
	generated := make(map[ogenapi.OperationName]bool, len(matches))
	for _, match := range matches {
		operation := ogenapi.OperationName(match[1])
		generated[operation] = true
		roles, ok := operationRoles[operation]
		if !ok {
			t.Errorf("operation %q is not mapped in operationRoles", operation)
			continue
		}
		if len(roles) == 0 {
			t.Errorf("operation %q has an empty role allowlist", operation)
		}
	}
	for operation := range operationRoles {
		if !generated[operation] {
			t.Errorf("operationRoles contains unknown operation %q", operation)
		}
	}
}
