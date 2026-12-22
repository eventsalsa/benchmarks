package migrations

import "testing"

func TestSplitSQLStatementsIgnoresCommentsAndQuotes(t *testing.T) {
	input := `-- leading comment with ; semicolon
CREATE TABLE alpha (value TEXT DEFAULT 'a;b');
/* block comment with ; semicolon */
CREATE TABLE beta (value TEXT);
-- trailing comment with ; semicolon
`
	statements := splitSQLStatements(input)
	if len(statements) != 2 {
		t.Fatalf("statement count = %d, want 2: %#v", len(statements), statements)
	}
	if statements[0] == "" || statements[1] == "" {
		t.Fatalf("empty statement produced: %#v", statements)
	}
}
