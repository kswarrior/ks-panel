package cli

import "github.com/example/kspanel/internal/builtin"

// The canned blueprint catalog lives in internal/builtin so the DB seeder
// (internal/db, which cannot import this package without an import cycle) can
// insert the same code-owned specs. Keep local aliases so the CLI code and
// tests keep their existing names.
type builtinTemplate = builtin.Template

var builtinTemplates = builtin.Templates

func findBuiltinTemplate(key string) *builtinTemplate {
	return builtin.Find(key)
}
