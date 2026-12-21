package mock

import (
	"bytes"
	"testing"
	"text/template"

	"github.com/MayR-Labs/mockpit-go/internal/fake"
)

// every snippet the console offers for fake data renders
func TestFakeCatalogSnippetsRender(t *testing.T) {
	for _, k := range fake.Catalog() {
		tpl, err := template.New("").Funcs(funcs).Parse(k.Snippet)
		if err != nil {
			t.Errorf("%s: %v", k.Snippet, err)
			continue
		}
		var b bytes.Buffer
		if err := tpl.Execute(&b, nil); err != nil || b.Len() == 0 {
			t.Errorf("%s: %q %v", k.Snippet, b.String(), err)
		}
	}
}
