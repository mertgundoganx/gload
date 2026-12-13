package faker

import (
	"strings"
	"testing"
)

func TestGenerateUUID(t *testing.T) {
	t.Parallel()
	result := Generate("id={{gen.uuid}}")
	if strings.Contains(result, "{{gen.uuid}}") {
		t.Error("placeholder not replaced")
	}
	if !strings.Contains(result, "-") {
		t.Error("UUID should contain dashes")
	}
	// UUID format: 8-4-4-4-12
	parts := strings.Split(strings.TrimPrefix(result, "id="), "-")
	if len(parts) != 5 {
		t.Errorf("expected 5 UUID parts, got %d", len(parts))
	}
}

func TestGenerateEmail(t *testing.T) {
	t.Parallel()
	result := Generate("{{gen.email}}")
	if !strings.Contains(result, "@") {
		t.Error("email should contain @")
	}
}

func TestGenerateName(t *testing.T) {
	t.Parallel()
	result := Generate("{{gen.name}}")
	if strings.Contains(result, "{{") {
		t.Error("placeholder not replaced")
	}
	if !strings.Contains(result, " ") {
		t.Error("name should have first and last")
	}
}

func TestGenerateInt(t *testing.T) {
	t.Parallel()
	result := Generate("num={{gen.int}}")
	if strings.Contains(result, "{{") {
		t.Error("not replaced")
	}
	if !strings.HasPrefix(result, "num=") {
		t.Error("prefix lost")
	}
}

func TestGenerateMultiple(t *testing.T) {
	t.Parallel()
	result := Generate("{{gen.name}} <{{gen.email}}> id:{{gen.uuid}}")
	if strings.Contains(result, "{{gen.") {
		t.Error("some placeholders not replaced")
	}
	if !strings.Contains(result, "@") {
		t.Error("email not generated")
	}
	if !strings.Contains(result, "-") {
		t.Error("UUID not generated")
	}
}

func TestGenerateNoPlaceholder(t *testing.T) {
	t.Parallel()
	input := "just a normal string"
	result := Generate(input)
	if result != input {
		t.Error("should not modify string without placeholders")
	}
}

func TestGenerateTimestamp(t *testing.T) {
	t.Parallel()
	result := Generate("{{gen.timestamp}}")
	if strings.Contains(result, "{{") {
		t.Error("not replaced")
	}
	if !strings.Contains(result, "T") {
		t.Error("RFC3339 should contain T")
	}
}

func TestMultipleSamePlaceholder(t *testing.T) {
	t.Parallel()
	result := Generate("{{gen.uuid}}-{{gen.uuid}}")
	if strings.Contains(result, "{{") {
		t.Error("not replaced")
	}
}

func TestGenerateEdgeCases(t *testing.T) {
	cases := map[string]string{
		"a {{gen.nope}} b":    "a {{gen.nope}} b",
		"head {{gen.unclosed": "head {{gen.unclosed",
		"{{gen.}}":            "{{gen.}}",
		"plain":               "plain",
	}
	for in, want := range cases {
		if got := Generate(in); got != want {
			t.Errorf("Generate(%q) = %q, want %q", in, got, want)
		}
	}

	got := Generate("x{{gen.{{gen.bool}}}}y")
	if got != "x{{gen.true}}y" && got != "x{{gen.false}}y" {
		t.Errorf("nested placeholder: %q", got)
	}

	got = Generate("{{gen.int100}}-{{gen.int100}}-{{gen.uuid}}")
	if strings.Contains(got, "{{") || strings.Count(got, "-") != 6 {
		t.Errorf("multiple placeholders not all replaced: %q", got)
	}
}

func BenchmarkGenerate(b *testing.B) {
	const body = `{"id":"{{gen.uuid}}","email":"{{gen.email}}","n":{{gen.int}},"ts":"{{gen.timestamp}}"}`
	b.ReportAllocs()
	for b.Loop() {
		_ = Generate(body)
	}
}
