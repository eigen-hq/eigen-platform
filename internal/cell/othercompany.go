package cell

// OtherCompany is another company whose platform a person has an account on
// too (E-1420): they switch there from their settings. It is a bookmark on
// their account here; neither platform learns anything about the other.
type OtherCompany struct {
	// Name is what that platform called its company when it was added; ""
	// while it has none.
	Name string `json:"name,omitempty"`
	// Domain is that platform's own, such as "example.com": its pages are
	// at start.<domain> and console.<domain>.
	Domain string `json:"domain"`
}

// MaxOtherCompanies is how many a person can keep.
const MaxOtherCompanies = 10
