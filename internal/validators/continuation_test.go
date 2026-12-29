package validators

import (
	"strings"
	"testing"
)

func repeatWords(prefix string, n int) string {
	words := make([]string, 0, n)
	for i := 0; i < n; i++ {
		words = append(words, prefix)
	}
	return strings.Join(words, " ")
}

func TestValidateContinuationHookAcceptsBilingualHeadings(t *testing.T) {
	cases := []struct {
		name    string
		heading string
	}{
		{"english h2", "## Continuation Hook"},
		{"spanish h2", "## Gancho de continuación"},
		{"spanish cómo continuar", "## Cómo continuar"},
		{"cliffhanger h2", "## Cliffhanger"},
		{"to be continued h2", "## To Be Continued"},
		{"next campaign h3", "### Next Campaign"},
		{"next chapter", "## Próximo capítulo"},
		{"open ending", "## Open Ending"},
		{"final abierto", "### Final abierto"},
		{"continuara", "## Continuará"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			md := "# Chapter 1\n\n" + tc.heading + "\n\n" + repeatWords("future", 55) + "\n"
			res := ValidateContinuationHook(md)
			if !res.Valid || len(res.Errors) != 0 {
				t.Fatalf("expected valid hook, got %+v", res)
			}
		})
	}
}

func TestValidateContinuationHookErrorsAndScoping(t *testing.T) {
	t.Run("missing heading", func(t *testing.T) {
		res := ValidateContinuationHook("# Chapter 1\n\n" + repeatWords("words", 80))
		if res.Valid || len(res.Errors) != 1 || res.Errors[0].Field != "continuation_hook_missing" {
			t.Fatalf("expected continuation_hook_missing, got %+v", res)
		}
	})

	t.Run("level 4 heading not accepted", func(t *testing.T) {
		md := "# Chapter 1\n\n#### Continuation Hook\n\n" + repeatWords("future", 80)
		res := ValidateContinuationHook(md)
		if res.Valid || res.Errors[0].Field != "continuation_hook_missing" {
			t.Fatalf("expected level-4 heading rejected, got %+v", res)
		}
	})

	t.Run("too short before next same level heading", func(t *testing.T) {
		md := "# Chapter 1\n\n## Continuation Hook\n\nToo short.\n\n## Notes\n\n" + repeatWords("future", 80)
		res := ValidateContinuationHook(md)
		if res.Valid || len(res.Errors) != 1 || res.Errors[0].Field != "continuation_hook_too_short" {
			t.Fatalf("expected continuation_hook_too_short, got %+v", res)
		}
	})

	t.Run("level 3 stops at next level 2", func(t *testing.T) {
		md := "# Chapter 1\n\n### Continuation Hook\n\nShort hook.\n\n## Appendix\n\n" + repeatWords("future", 80)
		res := ValidateContinuationHook(md)
		if res.Valid || res.Errors[0].Field != "continuation_hook_too_short" {
			t.Fatalf("expected too short before H2, got %+v", res)
		}
	})

	t.Run("level 3 counts nested level 4 content", func(t *testing.T) {
		md := "# Chapter 1\n\n### Continuation Hook\n\n#### Beat One\n\n" + repeatWords("future", 60) + "\n\n#### Beat Two\n\n" + repeatWords("more", 10)
		res := ValidateContinuationHook(md)
		if !res.Valid {
			t.Fatalf("expected nested h4 content counted, got %+v", res)
		}
	})

	t.Run("exactly minimum words valid", func(t *testing.T) {
		md := "## Continuation Hook\n\n" + repeatWords("future", MinContinuationHookWords)
		res := ValidateContinuationHook(md)
		if !res.Valid {
			t.Fatalf("expected exactly %d words valid, got %+v", MinContinuationHookWords, res)
		}
	})
}
