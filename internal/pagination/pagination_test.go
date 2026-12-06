package pagination

import "testing"

func ptr(n int) *int { return &n }

func TestFrom(t *testing.T) {
	cases := []struct {
		name          string
		page, perPage *int
		want          Window
	}{
		{"defaults", nil, nil, Window{Page: 1, PerPage: DefaultPerPage, Offset: 0}},
		{"second page", ptr(2), ptr(24), Window{Page: 2, PerPage: 24, Offset: 24}},
		{"a page below one is the first", ptr(0), ptr(10), Window{Page: 1, PerPage: 10, Offset: 0}},
		{"a negative page is the first", ptr(-3), nil, Window{Page: 1, PerPage: DefaultPerPage, Offset: 0}},
		{"a non-positive perPage is the default", ptr(3), ptr(0), Window{Page: 3, PerPage: DefaultPerPage, Offset: 48}},
		{"perPage is capped", ptr(2), ptr(5000), Window{Page: 2, PerPage: MaxPerPage, Offset: MaxPerPage}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := From(c.page, c.perPage); got != c.want {
				t.Fatalf("From() = %+v, want %+v", got, c.want)
			}
		})
	}
}
