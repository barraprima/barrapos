// Package archtest enforces the module rules from SYSTEM_DESIGN §14:
// modules do not import each other, and SQL in a module touches only its
// own schema. Breaking these makes later extraction into services costly.
package archtest

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const modulePath = "github.com/barraprima/barrapos/backend/internal/"

// module -> its Postgres schema
var modules = map[string]string{
	"tenant":   "tenant",
	"catalog":  "catalog",
	"orders":   "orders",
	"device":   "device",
	"payments": "payments",
	"push":     "push",
	"identity": "identity",
	"staff":    "staff",
	"ledger":   "ledger",
}

func TestModulesDoNotImportEachOther(t *testing.T) {
	for mod := range modules {
		for _, f := range goFiles(t, mod) {
			pf, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range pf.Imports {
				path := strings.Trim(imp.Path.Value, `"`)
				for other := range modules {
					if other != mod && (path == modulePath+other || strings.HasPrefix(path, modulePath+other+"/")) {
						t.Errorf("%s imports module %q; use an interface wired in internal/app", f, other)
					}
				}
			}
		}
	}
}

var schemaRef = regexp.MustCompile(`\b(tenant|device|payments|push|identity|staff|ledger|catalog|orders)\.[a-z_]+\b`)

func TestSQLTouchesOnlyOwnSchema(t *testing.T) {
	for mod, schema := range modules {
		for _, f := range goFiles(t, mod) {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, lit := range regexp.MustCompile("(?s)`[^`]*`").FindAllString(string(src), -1) {
				if !looksLikeSQL(lit) {
					continue
				}
				for _, m := range schemaRef.FindAllStringSubmatch(lit, -1) {
					if m[1] != schema {
						t.Errorf("%s: SQL references %q, outside schema %q", f, m[0], schema)
					}
				}
			}
		}
	}
}

func looksLikeSQL(s string) bool {
	l := strings.ToLower(s)
	return strings.Contains(l, "select ") || strings.Contains(l, "insert into") || strings.Contains(l, "update ") || strings.Contains(l, "delete from")
}

func goFiles(t *testing.T, mod string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", mod, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no files for module %s", mod)
	}
	return files
}
