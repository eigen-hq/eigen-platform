package format

// steps are how a cell's stored data came to today's form, one per change
// that is more than an addition: format First+n is the data after steps[n-1].
// Add at the end only and never edit or remove one that is in main; a cell
// or an export may be as old as the first. `make check` says when a step is
// missing and what it can look like:
//
//	{Rename("App", "spec.needs.db", "spec.needs.database")},
//	{Drop("App", "spec.legacy"), Default("Deploy", "spec.source.kind", "git")},
//	{Value("App", "spec.access.reach", "internal", "company")},
//	{Drop(Base, "Deployment/cell-system/cell-old")},
var steps = [][]Change{
	{Drop(Base, "Secret/cell-system/cell-signins")}, // E-1211: nobody's sign-in is kept any more
	{ // E-1560: the cell's own model is one of its Models; its file is downloaded again
		Drop(Base, "Deployment/cell-system/cell-llm"), Drop(Base, "Service/cell-system/cell-llm"),
		Drop(Base, "NetworkPolicy/cell-system/cell-llm"), Drop(Base, "PersistentVolumeClaim/cell-system/cell-llm"),
	},
	{ // E-1560: the open model of before is not in the list; the operator starts the one named here
		Value("Secret/cell-agent-llm", "{}", "cell-qwen3-4b-instruct-2507", "cell-gemma-4-e2b"),
		Value("Agent", "spec.model", "cell-qwen3-4b-instruct-2507", "cell-gemma-4-e2b"),
	},
}
