package cell

import "testing"

func TestMySQLReadOnly(t *testing.T) {
	for sql, want := range map[string]bool{
		"select count(*) from pages":           true,
		"  -- why\n# more\n/* x */ (SELECT 1)": true,
		"SHOW TABLES":                          true,
		"describe pages":                       true,
		"WITH c AS (SELECT 1) SELECT * FROM c": true,
		"BEGIN NOT ATOMIC SET SESSION TRANSACTION READ WRITE; COMMIT; DELETE FROM t; END": false,
		"/*!BEGIN NOT ATOMIC COMMIT; END */":                                              false,
		"SELECT 1 /*M!100000 , 2 */":                                                      false,
		"call wipe()":                                                                     false,
		"selector":                                                                        false,
		"1select":                                                                         false,
		"-- only a comment":                                                               false,
		"":                                                                                false,
	} {
		if got := MySQLReadOnly(sql); got != want {
			t.Errorf("%q: %t, want %t", sql, got, want)
		}
	}
}
