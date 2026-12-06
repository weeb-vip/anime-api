// Package pagination turns a GraphQL page/perPage pair into an offset and a
// limit, the same way for every paged query.
package pagination

const (
	DefaultPerPage = 24
	MaxPerPage     = 100
)

// Window is one page: which page, how many per page, and where it starts.
type Window struct {
	Page    int
	PerPage int
	Offset  int
}

// From reads the page/perPage arguments. page starts at 1 and anything below
// it means the first page; perPage defaults to DefaultPerPage and is capped
// at MaxPerPage, so no request can ask for everything at once -- the thing the
// paged queries exist to prevent.
func From(page *int, perPage *int) Window {
	p, size := 1, DefaultPerPage
	if page != nil && *page > 1 {
		p = *page
	}
	if perPage != nil && *perPage > 0 {
		size = *perPage
	}
	if size > MaxPerPage {
		size = MaxPerPage
	}
	return Window{Page: p, PerPage: size, Offset: (p - 1) * size}
}
