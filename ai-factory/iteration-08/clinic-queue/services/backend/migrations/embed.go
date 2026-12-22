// Package migrations embeds and applies the clinic-queue PostgreSQL DDL migrations.
package migrations

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed *.sql
var files embed.FS

// Apply executes every embedded SQL migration in lexicographic filename order.
func Apply(ctx context.Context, pool *pgxpool.Pool) error {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		for _, statement := range splitSQLStatements(string(raw)) {
			if _, err := pool.Exec(ctx, statement); err != nil {
				return fmt.Errorf("migration %s: %w", name, err)
			}
		}
	}
	return nil
}

func splitSQLStatements(sqlText string) []string {
	var statements []string
	var current strings.Builder
	hasCode := false
	flush := func() {
		if hasCode {
			statements = append(statements, strings.TrimSpace(current.String()))
		}
		current.Reset()
		hasCode = false
	}

	for i := 0; i < len(sqlText); i++ {
		c := sqlText[i]
		next := byte(0)
		if i+1 < len(sqlText) {
			next = sqlText[i+1]
		}
		if c == '-' && next == '-' {
			end := strings.IndexByte(sqlText[i:], '\n')
			if end < 0 {
				current.WriteString(sqlText[i:])
				break
			}
			current.WriteString(sqlText[i : i+end+1])
			i += end
			continue
		}
		if c == '/' && next == '*' {
			end := strings.Index(sqlText[i+2:], "*/")
			if end < 0 {
				current.WriteString(sqlText[i:])
				break
			}
			current.WriteString(sqlText[i : i+2+end+2])
			i += end + 3
			continue
		}
		if c == '\'' || c == '"' {
			quote := c
			current.WriteByte(c)
			hasCode = true
			i++
			for i < len(sqlText) {
				ch := sqlText[i]
				current.WriteByte(ch)
				if ch == quote {
					if i+1 < len(sqlText) && sqlText[i+1] == quote {
						i++
						current.WriteByte(sqlText[i])
					} else {
						break
					}
				}
				i++
			}
			continue
		}
		if c == '$' {
			if tag, ok := dollarQuoteTag(sqlText[i:]); ok {
				closing := strings.Index(sqlText[i+len(tag):], tag)
				if closing < 0 {
					current.WriteString(sqlText[i:])
					break
				}
				end := i + len(tag) + closing + len(tag)
				current.WriteString(sqlText[i:end])
				hasCode = true
				i = end - 1
				continue
			}
		}
		if c == ';' {
			flush()
			continue
		}
		current.WriteByte(c)
		if c != ' ' && c != '\t' && c != '\r' && c != '\n' {
			hasCode = true
		}
	}
	flush()
	return statements
}

func dollarQuoteTag(rest string) (string, bool) {
	if len(rest) < 2 || rest[0] != '$' {
		return "", false
	}
	for i := 1; i < len(rest); i++ {
		ch := rest[i]
		if ch == '$' {
			return rest[:i+1], true
		}
		if (ch < 'a' || ch > 'z') && (ch < 'A' || ch > 'Z') && (ch < '0' || ch > '9') && ch != '_' {
			return "", false
		}
	}
	return "", false
}
