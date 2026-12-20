package cell

import (
	"slices"
	"strings"
)

// MySQLReads are the statements a direct read in MariaDB or MySQL may
// start with (E-603).
var MySQLReads = []string{"SELECT", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "WITH", "TABLE", "VALUES"}

// MySQLReadOnly tells whether sql, a direct read in MariaDB or MySQL, starts
// with one of MySQLReads, past comments and parentheses, and holds no
// executable comment. A read-only session alone is not enough: MariaDB runs
// a compound block (BEGIN NOT ATOMIC ... END) as one statement, whose COMMIT
// ends the read-only transaction and whose SET SESSION TRANSACTION READ
// WRITE opens the next one to writes (tried on 12.3.4); so does a CALL of a
// procedure that commits.
func MySQLReadOnly(sql string) bool {
	if strings.Contains(sql, "/*!") || strings.Contains(strings.ToUpper(sql), "/*M!") {
		return false // its content runs as code
	}
	s := sql
	for {
		s = strings.TrimLeft(s, " \t\r\n(")
		switch {
		case strings.HasPrefix(s, "#"), strings.HasPrefix(s, "--"):
			i := strings.IndexByte(s, '\n')
			if i < 0 {
				return false
			}
			s = s[i:]
		case strings.HasPrefix(s, "/*"):
			i := strings.Index(s, "*/")
			if i < 0 {
				return false
			}
			s = s[i+2:]
		default:
			n := 0
			for n < len(s) && s[n]|0x20 >= 'a' && s[n]|0x20 <= 'z' {
				n++
			}
			// A keyword ends where a name could not go on.
			if n < len(s) && (s[n] == '_' || s[n] == '$' || s[n] >= '0' && s[n] <= '9' || s[n] >= 0x80) {
				return false
			}
			return slices.Contains(MySQLReads, strings.ToUpper(s[:n]))
		}
	}
}
