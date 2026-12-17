package definition

import (
	"testing"
	"time"
)

func emptyCtx() templateContext { return templateContext{Result: map[string]string{}} }

func TestApplyFilter(t *testing.T) {
	cases := []struct {
		name  string
		input string
		f     Filter
		want  string
	}{
		{"re_replace", "Season 2023", Filter{Name: "re_replace", Args: []string{`\bS(20\d{2})\b`, "$1"}}, "Season 2023"},
		{"re_replace captures", "S2023", Filter{Name: "re_replace", Args: []string{`S(\d+)`, "$1"}}, "2023"},
		{"replace", "a-b-c", Filter{Name: "replace", Args: []string{"-", " "}}, "a b c"},
		{"regexp match", "size: 1.5GB", Filter{Name: "regexp", Args: []string{`[\d.]+GB`}}, "1.5GB"},
		{"regexp capture group", "id=42", Filter{Name: "regexp", Args: []string{`id=(\d+)`}}, "42"},
		{"regexp no match", "nothing here", Filter{Name: "regexp", Args: []string{`\d+`}}, ""},
		{"trim", "  padded  ", Filter{Name: "trim"}, "padded"},
		{"tolower", "MixedCase", Filter{Name: "tolower"}, "mixedcase"},
		{"split", "a/b/c", Filter{Name: "split", Args: []string{"/", "1"}}, "b"},
		{"urldecode", "hello%20world", Filter{Name: "urldecode"}, "hello world"},
		{"base64decode", "aGVsbG8=", Filter{Name: "base64decode"}, "hello"},
		{"validfilename", `a<b>c:d"e`, Filter{Name: "validfilename"}, "a_b_c_d_e"},
		{"querystring", "https://example.invalid/x?id=99&y=2", Filter{Name: "querystring", Args: []string{"id"}}, "99"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := applyFilter(c.input, c.f, emptyCtx())
			if err != nil {
				t.Fatalf("applyFilter() returned error: %v", err)
			}
			if got != c.want {
				t.Errorf("applyFilter(%q, %+v) = %q, want %q", c.input, c.f, got, c.want)
			}
		})
	}
}

func TestApplyFilter_AppendPrepend_Templated(t *testing.T) {
	ctx := templateContext{Config: map[string]string{"suffix": "-tag"}, Result: map[string]string{}}
	got, err := applyFilter("base", Filter{Name: "append", Args: []string{"{{ .Config.suffix }}"}}, ctx)
	if err != nil {
		t.Fatalf("append returned error: %v", err)
	}
	if got != "base-tag" {
		t.Errorf("append = %q, want %q", got, "base-tag")
	}

	got, err = applyFilter("base", Filter{Name: "prepend", Args: []string{"pre-"}}, ctx)
	if err != nil {
		t.Fatalf("prepend returned error: %v", err)
	}
	if got != "pre-base" {
		t.Errorf("prepend = %q, want %q", got, "pre-base")
	}
}

func TestApplyFilter_WrongArgCount(t *testing.T) {
	_, err := applyFilter("x", Filter{Name: "replace", Args: []string{"only-one"}}, emptyCtx())
	if err == nil {
		t.Fatal("replace with 1 arg: want an error, got nil")
	}
}

func TestApplyFilter_Unknown(t *testing.T) {
	_, err := applyFilter("x", Filter{Name: "not_a_real_filter"}, emptyCtx())
	if err == nil {
		t.Fatal("unknown filter: want an error, got nil")
	}
}

func TestApplyFilters_Chain(t *testing.T) {
	filters := []Filter{
		{Name: "trim"},
		{Name: "replace", Args: []string{"-", " "}},
		{Name: "tolower"},
	}
	got, err := applyFilters("  FOO-BAR  ", filters, emptyCtx())
	if err != nil {
		t.Fatalf("applyFilters() returned error: %v", err)
	}
	if got != "foo bar" {
		t.Errorf("applyFilters() = %q, want %q", got, "foo bar")
	}
}

func TestDotNetToGoLayout(t *testing.T) {
	cases := map[string]string{
		"yyyy-MM-dd HH:mm:ss": "2006-01-02 15:04:05",
		"MMM. d yy":           "Jan. 2 06",
		"dd/MM/yyyy":          "02/01/2006",
	}
	for input, want := range cases {
		if got := dotNetToGoLayout(input); got != want {
			t.Errorf("dotNetToGoLayout(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestApplyDateParse(t *testing.T) {
	got := applyDateParse("2024-01-15 10:30:00", "yyyy-MM-dd HH:mm:ss")
	want := "2024-01-15T10:30:00Z"
	if got != want {
		t.Errorf("applyDateParse() = %q, want %q", got, want)
	}

	// Unparseable input passes through unchanged rather than erroring.
	if got := applyDateParse("not a date", "yyyy-MM-dd"); got != "not a date" {
		t.Errorf("applyDateParse() on garbage = %q, want unchanged input", got)
	}
}

func TestApplyTimeAgo(t *testing.T) {
	if got := applyTimeAgo("unparseable nonsense"); got != "unparseable nonsense" {
		t.Errorf("applyTimeAgo() on garbage = %q, want unchanged input", got)
	}
	// "N hours ago" should produce a real, parseable RFC3339 timestamp in the past.
	got := applyTimeAgo("2 hours ago")
	if _, err := time.Parse(time.RFC3339, got); err != nil {
		t.Errorf("applyTimeAgo(%q) = %q, not valid RFC3339: %v", "2 hours ago", got, err)
	}
}
