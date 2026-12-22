package compare

import (
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSQLIdentifierBytesAgreeAcrossChecks(t *testing.T) {
	for _, mode := range []sqlQuoteMode{
		sqlQuoteStandard, sqlQuoteBackslash, sqlQuoteMySQLANSI, sqlQuotePostgres, sqlQuotePostgresBackslash, sqlQuoteSQLite,
	} {
		for _, mysqlComments := range []bool{false, true} {
			for _, name := range []string{"café$tag$", "列$tag$", string([]byte{'c', 0x80, '$', 't', '$'})} {
				statement := "SELECT " + name + "; SELECT 1"
				assert.Equal(t, []string{"SELECT", strings.ToUpper(name), ";", "SELECT", "1"},
					sqlSecurityTokens(statement, mode, mysqlComments))
				assert.Equal(t, []string{"SELECT", "\x00" + name, ";", "SELECT", "1"},
					sqlSecurityTokens(statement, mode, mysqlComments, true))
			}
		}
	}
}

func TestSQLSafetySeesTokensAfterUnicodeIdentifiers(t *testing.T) {
	const statement = "SELECT café$tag$ FROM sample; SELECT pg_read_file"
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	err = ValidateSQLSafety(statement)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "PG_READ_FILE")
	_, err = query(db, statement)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "PG_READ_FILE")
	_, err = exec(db, statement)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "PG_READ_FILE")
	_, err = ExecSqlsInDbs([]string{statement}, db)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "PG_READ_FILE")
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestSQLUnicodeIdentifierCompatibility(t *testing.T) {
	for _, statement := range []string{
		"SELECT café$tag$ FROM sample",
		"SELECT épg_authid FROM sample",
		"SELECT 列 FROM 数据",
		"SELECT 'ordinary UTF-8 data é中文'",
	} {
		assert.NoError(t, ValidateSQLSafety(statement), statement)
	}
}
