package fake

import (
	"slices"
	"testing"
)

func TestCatalogCoversEveryGenerator(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range Catalog() {
		if seen[k.Name] {
			t.Errorf("%s is listed twice", k.Name)
		}
		seen[k.Name] = true
		if _, ok := Generators[k.Name]; !ok {
			t.Errorf("%s is in the catalog but has no generator", k.Name)
		}
		if !slices.Contains(KindGroups, k.Group) {
			t.Errorf("%s: unknown group %q", k.Name, k.Group)
		}
		if k.Example == nil || k.Label == "" {
			t.Errorf("%s: missing label or example", k.Name)
		}
	}
	for name := range Generators {
		if !seen[name] {
			t.Errorf("generator %s is missing from the catalog", name)
		}
	}
}
