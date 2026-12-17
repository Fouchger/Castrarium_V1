package ratings

import "testing"

func TestJaroSimilarity(t *testing.T) {
	cases := []struct {
		a, b string
		want float64
	}{
		{"", "", 1},
		{"MARTHA", "", 0},
		{"MARTHA", "MARTHA", 1},
		{"MARTHA", "MARHTA", 0.9444444444444445},
		{"DWAYNE", "DUANE", 0.8222222222222223},
		{"DIXON", "DICKSONX", 0.7666666666666666},
	}
	for _, c := range cases {
		got := jaroSimilarity([]rune(c.a), []rune(c.b))
		if diff := got - c.want; diff > 1e-9 || diff < -1e-9 {
			t.Errorf("jaroSimilarity(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
