package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// yamlToJSON converts YAML to JSON without going through Go maps, so mapping
// keys keep their order (response bodies stay as the author wrote them)
func yamlToJSON(data []byte) ([]byte, error) {
	var n yaml.Node
	if err := yaml.Unmarshal(data, &n); err != nil {
		return nil, err
	}
	if n.Kind == 0 || (n.Kind == yaml.DocumentNode && len(n.Content) == 0) {
		return []byte("{}"), nil
	}
	var b bytes.Buffer
	if err := writeNode(&b, &n); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeNode(b *bytes.Buffer, n *yaml.Node) error {
	switch n.Kind {
	case yaml.DocumentNode:
		return writeNode(b, n.Content[0])
	case yaml.AliasNode:
		return writeNode(b, n.Alias)
	case yaml.MappingNode:
		b.WriteByte('{')
		first := true
		var pairs func(m *yaml.Node) error
		pairs = func(m *yaml.Node) error {
			for i := 0; i+1 < len(m.Content); i += 2 {
				k, v := m.Content[i], m.Content[i+1]
				if k.Value == "<<" && k.Tag == "!!merge" {
					t := v
					if t.Kind == yaml.AliasNode {
						t = t.Alias
					}
					if t.Kind != yaml.MappingNode {
						return fmt.Errorf("line %d: merge key needs a mapping", k.Line)
					}
					if err := pairs(t); err != nil {
						return err
					}
					continue
				}
				if !first {
					b.WriteByte(',')
				}
				first = false
				key, _ := json.Marshal(k.Value)
				b.Write(key)
				b.WriteByte(':')
				if err := writeNode(b, v); err != nil {
					return err
				}
			}
			return nil
		}
		if err := pairs(n); err != nil {
			return err
		}
		b.WriteByte('}')
	case yaml.SequenceNode:
		b.WriteByte('[')
		for i, c := range n.Content {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeNode(b, c); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case yaml.ScalarNode:
		switch n.ShortTag() {
		case "!!null":
			b.WriteString("null")
		case "!!bool":
			var v bool
			if err := n.Decode(&v); err != nil {
				return err
			}
			b.WriteString(strconv.FormatBool(v))
		case "!!int":
			var v int64
			if err := n.Decode(&v); err != nil {
				return fmt.Errorf("line %d: %w", n.Line, err)
			}
			b.WriteString(strconv.FormatInt(v, 10))
		case "!!float":
			var v float64
			if err := n.Decode(&v); err != nil {
				return fmt.Errorf("line %d: %w", n.Line, err)
			}
			if math.IsInf(v, 0) || math.IsNaN(v) {
				return fmt.Errorf("line %d: %s can't be represented in JSON", n.Line, n.Value)
			}
			b.WriteString(strconv.FormatFloat(v, 'f', -1, 64))
		default:
			s, _ := json.Marshal(n.Value)
			b.Write(s)
		}
	}
	return nil
}

// jsonToYAML parses JSON as YAML (JSON is YAML's flow style) and re-emits it
// in block style, keeping key order
func jsonToYAML(js []byte) ([]byte, error) { return jsonToYAMLKeeping(js, nil) }

// jsonToYAMLKeeping is jsonToYAML that also carries the comments of old (the
// file being replaced) over to the keys and items still there
func jsonToYAMLKeeping(js, old []byte) ([]byte, error) {
	var n yaml.Node
	if err := yaml.Unmarshal(js, &n); err != nil {
		return nil, err
	}
	blockStyle(&n)
	if len(old) > 0 {
		var o yaml.Node
		if yaml.Unmarshal(old, &o) == nil {
			copyComments(&o, &n)
		}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&n); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func blockStyle(n *yaml.Node) {
	n.Style = 0
	if n.Kind == yaml.ScalarNode && n.Tag == "!!str" && strings.Contains(n.Value, "\n") {
		n.Style = yaml.LiteralStyle
	}
	for _, c := range n.Content {
		blockStyle(c)
	}
}

// copyComments moves comments from the old tree to the new one: mapping
// values by key, sequence items by position (or by "id" when both have one).
// Mapping keys also keep the order the old file had them in, since maps
// (rules, headers, messages) come back from JSON sorted.
func copyComments(o, n *yaml.Node) {
	if o == nil || n == nil {
		return
	}
	if o.Kind == yaml.AliasNode {
		o = o.Alias
	}
	n.HeadComment, n.LineComment, n.FootComment = o.HeadComment, o.LineComment, o.FootComment
	switch {
	case o.Kind == yaml.DocumentNode && n.Kind == yaml.DocumentNode && len(o.Content) > 0 && len(n.Content) > 0:
		copyComments(o.Content[0], n.Content[0])
	case o.Kind == yaml.MappingNode && n.Kind == yaml.MappingNode:
		old := map[string][2]*yaml.Node{}
		for i := 0; i+1 < len(o.Content); i += 2 {
			old[o.Content[i].Value] = [2]*yaml.Node{o.Content[i], o.Content[i+1]}
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if kv, ok := old[n.Content[i].Value]; ok {
				copyComments(kv[0], n.Content[i])
				copyComments(kv[1], n.Content[i+1])
			}
		}
		keepOrder(o, n)
	case o.Kind == yaml.SequenceNode && n.Kind == yaml.SequenceNode:
		byID := map[string]*yaml.Node{}
		for _, c := range o.Content {
			if id := idOf(c); id != "" {
				byID[id] = c
			}
		}
		for i, c := range n.Content {
			if m, ok := byID[idOf(c)]; ok && idOf(c) != "" {
				copyComments(m, c)
			} else if i < len(o.Content) && idOf(o.Content[i]) == idOf(c) {
				copyComments(o.Content[i], c)
			}
		}
	}
}

func idOf(n *yaml.Node) string {
	if n.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if k := n.Content[i].Value; k == "id" || k == "name" {
			return k + "=" + n.Content[i+1].Value
		}
	}
	return ""
}

// keepOrder sorts n's keys into the order o had them in. A key o doesn't
// have stays just before the key that follows it in n, unless n's keys are
// in alphabetical order (a Go map): then new keys go last.
func keepOrder(o, n *yaml.Node) {
	at := map[string]int{}
	for i := 0; i+1 < len(o.Content); i += 2 {
		at[o.Content[i].Value] = i / 2
	}
	type pair struct {
		k, v *yaml.Node
		rank float64
	}
	pairs := make([]pair, 0, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		pairs = append(pairs, pair{k: n.Content[i], v: n.Content[i+1]})
	}
	alphabetical := sort.SliceIsSorted(pairs, func(i, j int) bool { return pairs[i].k.Value < pairs[j].k.Value })
	next := float64(len(at))
	for i := len(pairs) - 1; i >= 0; i-- {
		if r, ok := at[pairs[i].k.Value]; ok {
			pairs[i].rank, next = float64(r), float64(r)
		} else if alphabetical {
			pairs[i].rank = float64(len(at) + i)
		} else {
			pairs[i].rank = next - 0.5
		}
	}
	sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].rank < pairs[j].rank })
	for i, p := range pairs {
		n.Content[2*i], n.Content[2*i+1] = p.k, p.v
	}
}
