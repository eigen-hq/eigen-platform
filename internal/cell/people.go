package cell

// People is the ConfigMap in SystemNamespace that says when people, groups or
// what someone may open last changed (E-1459); PeopleChanged is the time. The
// API writes it, and the operator tells the apps at once.
const (
	People        = "cell-people"
	PeopleChanged = "changedAt"
)
