package cell

import (
	"regexp"
	"strconv"
)

var yamlLine = regexp.MustCompile(`\bline (\d+):`)

// YAMLLine is the line of a file at which err, from reading it as YAML, says
// its mistake is; 0 where it names none.
func YAMLLine(err error) int {
	m := yamlLine.FindStringSubmatch(err.Error())
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}
