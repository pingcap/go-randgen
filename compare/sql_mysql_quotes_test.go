package compare

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSQLMySQLBacktickBoundary(t *testing.T) {
	const statement = "SELECT `name\\`; SELECT 1"
	assert.Equal(t, []string{"SELECT", "NAME", ";", "SELECT", "1"},
		sqlSecurityTokens(statement, sqlQuoteBackslash, true))
	assert.Equal(t, []string{"SELECT", "\"name\\", ";", "SELECT", "1"},
		sqlSecurityTokens(statement, sqlQuoteBackslash, true, true))
}

func TestSQLMySQLQuoteModes(t *testing.T) {
	for _, tc := range []struct {
		name      string
		statement string
		mode      sqlQuoteMode
		want      []string
	}{
		{"string backslash", `SELECT 'value\' AS label'; SELECT 1`, sqlQuoteBackslash,
			[]string{"SELECT", ";", "SELECT", "1"}},
		{"ANSI string backslash", `SELECT 'value\' AS label'; SELECT 1`, sqlQuoteMySQLANSI,
			[]string{"SELECT", ";", "SELECT", "1"}},
		{"double quoted string", `SELECT "value\" AS label"; SELECT 1`, sqlQuoteBackslash,
			[]string{"SELECT", "\"value\\\" AS label", ";", "SELECT", "1"}},
		{"ANSI identifier", `SELECT "name\"; SELECT 1`, sqlQuoteMySQLANSI,
			[]string{"SELECT", "\"name\\", ";", "SELECT", "1"}},
		{"ANSI doubled identifier", `SELECT "na""me\"; SELECT 1`, sqlQuoteMySQLANSI,
			[]string{"SELECT", "\"na\"\"me\\", ";", "SELECT", "1"}},
		{"standard no backslash", `SELECT 'value\'; SELECT 1`, sqlQuoteStandard,
			[]string{"SELECT", ";", "SELECT", "1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, sqlSecurityTokens(tc.statement, tc.mode, true, true))
		})
	}
	for _, mode := range []sqlQuoteMode{sqlQuoteBackslash, sqlQuoteMySQLANSI} {
		for _, quote := range []string{"`", "\""} {
			if mode == sqlQuoteBackslash && quote == "\"" {
				continue // Double quotes use string escapes in ordinary MySQL mode.
			}
			statement := `SELECT 'value\' AS label', ` + quote + "name\\" + quote + "; SELECT 1"
			assert.Equal(t, []string{"SELECT", ",", "\"name\\", ";", "SELECT", "1"},
				sqlSecurityTokens(statement, mode, true, true))
			// MySQL comments end at the first terminator, even alongside escaped strings.
			statement += " /* outer /* inner */ SELECT 2 /* */"
			assert.Equal(t, []string{"SELECT", ",", "\"name\\", ";", "SELECT", "1", "SELECT", "2"},
				sqlSecurityTokens(statement, mode, true, true))
		}
	}
}
