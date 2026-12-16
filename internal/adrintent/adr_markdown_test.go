package adrintent

import (
	"strings"
	"testing"
)

func TestParseDecisionSectionExtractsTopLevelBullets(t *testing.T) {
	input := "# ADR\n\n## Context\ntext\n\n## 決定 (Decision)\n\n- 採用する方式。\n- Use the selected approach.\n\n## Consequences\n- outside\n"
	got, err := ParseDecisionSection(input)
	if err != nil {
		t.Fatalf("ParseDecisionSection() error = %v", err)
	}
	if got.OriginalText != "## 決定 (Decision)\n\n- 採用する方式。\n- Use the selected approach.\n\n" {
		t.Fatalf("OriginalText = %q", got.OriginalText)
	}
	if len(got.Bullets) != 2 {
		t.Fatalf("len(Bullets) = %d, want 2", len(got.Bullets))
	}
	if got.Bullets[0] != (DecisionBullet{Text: "採用する方式。", Line: 8}) {
		t.Errorf("Bullets[0] = %#v", got.Bullets[0])
	}
	if got.Bullets[1] != (DecisionBullet{Text: "Use the selected approach.", Line: 9}) {
		t.Errorf("Bullets[1] = %#v", got.Bullets[1])
	}
}

func TestParseDecisionSectionSupportsEnglishHeadingAndCRLF(t *testing.T) {
	input := "# ADR\r\n\r\n## Decision\r\n\r\n* Use option A.\r\n\r\n## Context\r\n"
	got, err := ParseDecisionSection(input)
	if err != nil {
		t.Fatalf("ParseDecisionSection() error = %v", err)
	}
	if got.OriginalText != "## Decision\r\n\r\n* Use option A.\r\n\r\n" {
		t.Fatalf("OriginalText = %q", got.OriginalText)
	}
	if len(got.Bullets) != 1 || got.Bullets[0].Line != 5 || got.Bullets[0].Text != "Use option A." {
		t.Fatalf("Bullets = %#v", got.Bullets)
	}
}

func TestParseDecisionSectionDoesNotTreatFencedHeadingsAsBoundaries(t *testing.T) {
	input := "# ADR\n\n```md\n## Decision\n- fake\nDecision\n--------\n- setext fake\n```\n\n## Decision\n- real\n\n## Context\n"
	got, err := ParseDecisionSection(input)
	if err != nil {
		t.Fatalf("ParseDecisionSection() error = %v", err)
	}
	if len(got.Bullets) != 1 || got.Bullets[0].Text != "real" || got.Bullets[0].Line != 12 {
		t.Fatalf("Bullets = %#v", got.Bullets)
	}
}

func TestParseDecisionSectionAllowsUnrelatedHTMLBlocksAndSetextBoundary(t *testing.T) {
	input := "<div>\n## Decision\n- fake\n## Context\n</div>\n\n## Decision\n- real\n\nConsequences\n-----------\n- outside\n"
	got, err := ParseDecisionSection(input)
	if err != nil {
		t.Fatalf("ParseDecisionSection() error = %v", err)
	}
	if len(got.Bullets) != 1 || got.Bullets[0].Text != "real" {
		t.Fatalf("Bullets = %#v", got.Bullets)
	}
	if strings.Contains(got.OriginalText, "fake") || strings.Contains(got.OriginalText, "Consequences") {
		t.Fatalf("OriginalText includes content outside the real Decision section: %q", got.OriginalText)
	}
}

func TestParseDecisionSectionAcceptsThreeSpaceSetextBoundary(t *testing.T) {
	input := "## Decision\n- one\n\n   Consequences\n   ---\n- outside\n"
	got, err := ParseDecisionSection(input)
	if err != nil {
		t.Fatalf("ParseDecisionSection() error = %v", err)
	}
	if len(got.Bullets) != 1 || got.Bullets[0].Text != "one" {
		t.Fatalf("Bullets = %#v", got.Bullets)
	}
}

func TestParseDecisionSectionKeepsPreAndScriptBlocksOpaqueAcrossBlankLines(t *testing.T) {
	for _, tag := range []string{"pre", "script"} {
		t.Run(tag, func(t *testing.T) {
			input := "<" + tag + ">\n\n## Decision\n- fake\n</" + tag + ">\n\n## Decision\n- real\n\n## Context\n"
			got, err := ParseDecisionSection(input)
			if err != nil {
				t.Fatalf("ParseDecisionSection() error = %v", err)
			}
			if len(got.Bullets) != 1 || got.Bullets[0].Text != "real" {
				t.Fatalf("Bullets = %#v", got.Bullets)
			}
		})
	}
}

func TestParseDecisionSectionRejectsQuoteFollowedByHorizontalRule(t *testing.T) {
	for _, quote := range []string{"> 追加の決定。", ">追加の決定。", "   > 追加の決定。"} {
		t.Run(quote, func(t *testing.T) {
			input := "## Decision\n- 採用する方式。\n\n" + quote + "\n---\n- もう一つの決定。\n"
			got, err := ParseDecisionSection(input)
			if err == nil || !strings.Contains(err.Error(), "line 4") {
				t.Fatalf("ParseDecisionSection() = %#v, error = %v, want rejection at line 4", got, err)
			}
			if got.OriginalText != "" || len(got.Bullets) != 0 {
				t.Fatalf("rejected Decision section retained a partial result: %#v", got)
			}
		})
	}
}

func TestParseDecisionSectionFailsClosed(t *testing.T) {
	tests := []struct {
		name, input, want string
	}{
		{"missing", "# ADR\n## Context\ntext\n", "missing"},
		{"level three", "### Decision\n- one\n## Context\n", "level 2"},
		{"closing hash without whitespace", "## Decision#\n- one\n", "missing"},
		{"html comment heading", "<!--\n## Decision\n- hidden\n## Context\n-->\n", "missing"},
		{"html comment in section", "## Decision\n- one\n<!--\n- hidden\n-->\n", "HTML comment"},
		{"duplicate", "## Decision\n- one\n## 決定 (Decision)\n- two\n", "ambiguous"},
		{"setext duplicate", "## Decision\n- one\n\nDecision\n--------\n- two\n", "ambiguous"},
		{"four-space separator cannot end decision", "## Decision\n- 採用する方式。\n\n追加の決定を文章で記載する。\n    ---\n- もう一つの決定。\n", "line 4"},
		{"tab separator cannot end decision", "## Decision\n- one\n\nmore decision prose\n\t---\n- two\n", "line 4"},
		{"four-space setext title cannot end decision", "## Decision\n- one\n\n    Consequences\n---\n- two\n", "line 4"},
		{"tab setext title cannot end decision", "## Decision\n- one\n\n\tConsequences\n---\n- two\n", "line 4"},
		{"short setext duplicate", "## Decision\n- one\n\n## Context\n\nDecision\n--\n- two\n", "ambiguous"},
		{"setext only", "Context\n-------\n\nDecision\n--------\n- one\n", "Setext"},
		{"html block fake decision", "<div>\n## Decision\n- fake\n## Context\n</div>\n", "HTML block"},
		{"empty div keeps following headings opaque to blank", "<div></div>\n## Decision\n- fake\n## Context\n</div>\n", "HTML block"},

		{"zero", "## Decision\n\n## Context\n", "no top-level"},
		{"paragraph", "## Decision\nA decision paragraph.\n", "line 2"},
		{"nested item", "## Decision\n- one\n  - nested\n", "line 3"},
		{"nested heading", "## Decision\n- one\n### Subheading\n- two\n", "line 3"},
		{"fence", "## Decision\n- one\n```\n## Context\n", "unclosed fence"},
		{"decision fence", "## Decision\n- one\n```text\n- hidden\n```\n", "fenced"},
		{"numbered item", "## Decision\n1. one\n", "line 2"},
		{"thematic break", "## Decision\n- - -\n", "thematic break"},
		{"same line nested item", "## Decision\n- - nested\n", "nested list"},
		{"bullet heading", "## Decision\n- ### Heading\n", "heading syntax"},
		{"bullet fence", "## Decision\n- ```lang\n", "fenced code"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseDecisionSection(tt.input)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ParseDecisionSection() error = %v, want substring %q", err, tt.want)
			}
		})
	}
}
