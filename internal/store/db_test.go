package store

import (
	"os"
	"testing"
)

// testDB is the database of make db-test, empty: what another test left there
// is gone, a schema from the future and the extensions too.
func testDB(t *testing.T) *DB {
	t.Helper()
	uri := os.Getenv("CELL_TEST_DATABASE")
	if uri == "" {
		t.Skip("CELL_TEST_DATABASE is not set")
	}
	db, err := Open(t.Context(), uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if _, err := db.pool.Exec(t.Context(), "drop schema public cascade; create schema public"); err != nil {
		t.Fatal(err)
	}
	return db
}

// testVectors is testDB with the vector extension, which the operator adds to
// a cell's database.
func testVectors(t *testing.T) *DB {
	t.Helper()
	db := testDB(t)
	if _, err := db.pool.Exec(t.Context(), "create extension vector"); err != nil {
		t.Fatal(err)
	}
	db.pool.Reset()
	return db
}
