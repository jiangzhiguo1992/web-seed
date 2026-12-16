package contractspec

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestYAMLv4ClassicEncoderPreservesScaffoldLayout(t *testing.T) {
	const src = "id: data.tables.note\nsummary: \"说明\"\nrows:\n  - { id: alpha, description: \"说明\" }\n"
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		t.Fatal(err)
	}
	b, err := marshal2(&doc)
	if err != nil {
		t.Fatal(err)
	}
	out := string(b)
	if !strings.Contains(out, "rows:\n  - {id: alpha, description: \"说明\"}\n") {
		t.Fatalf("classic encoder must keep 2-space block indentation and inline flow mapping:\n%s", out)
	}
	if strings.HasPrefix(out, "---") {
		t.Fatalf("classic encoder must not add a document marker:\n%s", out)
	}
	var round yaml.Node
	if err := yaml.Unmarshal(b, &round); err != nil {
		t.Fatal(err)
	}
	top := round.Content[0]
	rows := yamlChild(top, "rows")
	if rows == nil || rows.Kind != yaml.SequenceNode || len(rows.Content) != 1 {
		t.Fatalf("rows must remain a single sequence item:\n%s", out)
	}
	item := rows.Content[0]
	if item.Style != yaml.FlowStyle {
		t.Fatalf("flow mapping style lost after round trip:\n%s", out)
	}
	if desc := yamlChild(item, "description"); desc == nil || desc.Style != yaml.DoubleQuotedStyle {
		t.Fatalf("double-quoted scalar style lost after round trip:\n%s", out)
	}
}

func TestYAMLv4ClassicDecoderKeepsKnownFieldsStrict(t *testing.T) {
	var target struct {
		ID string `yaml:"id"`
	}
	dec := yaml.NewDecoder(strings.NewReader("id: x\nunknown: y\n"))
	dec.KnownFields(true)
	if err := dec.Decode(&target); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Fatalf("KnownFields(true) must still reject unknown fields, got %v", err)
	}

	dec = yaml.NewDecoder(strings.NewReader("id: x\n"))
	dec.KnownFields(true)
	if err := dec.Decode(&target); err != nil {
		t.Fatalf("known field rejected: %v", err)
	}
	if target.ID != "x" {
		t.Fatalf("decoded id = %q, want x", target.ID)
	}
}

func yamlChild(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}
