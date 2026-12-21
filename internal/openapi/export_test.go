package openapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

func TestExportListsFieldRules(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "mockpit.yaml")
	src := `routes:
  - method: POST
    path: /signup
    validate:
      rules:
        email: required|email:rfc,dns
        age: [integer, "between:18,65"]
        contact:
          any_of: [email, "integer|min:1"]
    responses: [{ status: 201 }]
`
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := config.Load([]string{p})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			Rules json.RawMessage `json:"x-mockpit-rules"`
		} `json:"paths"`
	}
	raw, _ := json.Marshal(Generate(set, "test"))
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	b := doc.Paths["/signup"]["post"].Rules
	got := string(b)
	for _, want := range []string{
		`{"field":"age","in":"query or body","rules":[{"rule":"integer","summary":`,
		`"text":"between:18,65"`,
		`"text":"email:rfc,dns"`,
		`"rule":"any_of"`,
		`"alternatives":[[{"rule":"email"`,
		`"text":"any_of: email or integer|min:1"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rules list lacks %s\n%s", want, got)
		}
	}
}
