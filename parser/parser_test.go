package parser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseWithAngleBracketIncludeInIncludePaths(t *testing.T) {
	tmp := t.TempDir()
	incDir := filepath.Join(tmp, "inc")
	if err := os.MkdirAll(incDir, 0o755); err != nil {
		t.Fatal(err)
	}
	depHeader := filepath.Join(incDir, "dep_angle_test.h")
	if err := os.WriteFile(depHeader, []byte("typedef int dep_angle_val_t;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mainHeader := filepath.Join(tmp, "main.h")
	if err := os.WriteFile(mainHeader, []byte("#include <dep_angle_test.h>\nextern dep_angle_val_t get_val(void);\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	ast, err := ParseWith(&Config{
		SourcesPaths: []string{mainHeader},
		IncludePaths: []string{incDir},
	})
	if err != nil {
		t.Fatalf("ParseWith failed for angle-bracket include in IncludePaths: %v", err)
	}
	if ast == nil {
		t.Fatal("expected non-nil AST")
	}
}
