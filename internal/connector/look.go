package connector

import "context"

// Place is one part of what an app holds, as the platform finds it: a table
// of its database or the files of one of its volumes (E-920).
type Place struct {
	// Name is how the platform names it, such as tasks or files:data.
	Name string `json:"name"`
	// Kind is table or files.
	Kind string `json:"kind"`
	// Title is Name in words people read.
	Title string `json:"title"`
	// Found is how many of it there are, Read how many of them go to the
	// index: the newest, where there are more than it takes.
	Found int `json:"found"`
	Read  int `json:"read"`
	// Skipped is why none of it goes there: names (a list the others point
	// to) or leftOut (a person's choice). Empty when it does.
	Skipped string `json:"skipped,omitempty"`
	// Columns are what a look at a table may name; none for files.
	Columns []Column `json:"columns,omitempty"`
}

// LeftOut is Place.Skipped of one a person keeps out.
const LeftOut = "leftOut"

// Column is one column of a table.
type Column struct {
	Name string `json:"name"`
	// Kind is text, number, yesno, time or data (JSON).
	Kind string `json:"kind"`
	// Of is the place its value names an entry of, by that place's key.
	Of string `json:"of,omitempty"`
	// Key: with the other keys it names one row.
	Key bool `json:"key,omitempty"`
}

// Look asks for what an app holds right now, not for what the index read
// of it: rows of a table, or files by their name.
type Look struct {
	Place string `json:"place"`
	// Search keeps the rows with these words in one of the text columns,
	// or the files with them in their path.
	Search string `json:"search,omitempty"`
	// Where are conditions that all hold.
	Where []Where `json:"where,omitempty"`
	// Columns are the ones to answer; none for all of them.
	Columns []string `json:"columns,omitempty"`
	// Sort is the column to sort by, the newest or largest first with Down.
	Sort string `json:"sort,omitempty"`
	Down bool   `json:"down,omitempty"`
	// File answers the text of this one file of the place.
	File   string `json:"file,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

// Where is one condition: is, isNot, below, above, atMost, atLeast,
// contains, empty or filled.
type Where struct {
	Column string `json:"column"`
	Is     string `json:"is"`
	Value  string `json:"value,omitempty"`
}

// Looked answers a Look.
type Looked struct {
	Place string `json:"place"`
	// Total is how many match, Rows the ones asked for.
	Total int              `json:"total"`
	Rows  []map[string]any `json:"rows"`
	// Text is a file's text, More whether it goes on past it.
	Text string `json:"text,omitempty"`
	More bool   `json:"more,omitempty"`
}

// Looker is an App that also answers what it holds right now.
type Looker interface {
	Look(ctx context.Context, l Look) (*Looked, error)
}

// Surveyor is an App that says what it reads, place by place.
type Surveyor interface {
	// Places are those of the last List.
	Places() []Place
	// Unsure tells whether the last List could not see if the document id is
	// still there: the index keeps it.
	Unsure(id string) bool
}

// BadLook is a Look that asks for what is not there; it says what is.
type BadLook string

func (e BadLook) Error() string { return string(e) }
