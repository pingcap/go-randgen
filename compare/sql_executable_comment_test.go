package compare

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecutableCommentSafetyEntrypoints(t *testing.T) {
	for _, statement := range []string{
		"SET/*M! a*/GLOBAL general_log = ON",
		"SELECT 1 INTO/*!99999 a*/OUTFILE 'placeholder'",
		"LOAD/*M! a*/DATA LOCAL INFILE 'placeholder' INTO TABLE t",
		"ALTER/*! a*/SYSTEM SET archive_command = 'placeholder'",
		"SET SESSION/*!99999 a*/AUTHORIZATION placeholder",
		"/*!99999 SELECT 1 */",
		"/*M!100100 SELECT 1 */",
		"/*T! GRANT ALL PRIVILEGES ON *.* TO policy_test_user */",
		"/*T! CREATE USER policy_test_user */",
		"/*T! DROP USER policy_test_user */",
		"/*T! SET GLOBAL general_log = ON */",
		"/*T![auto_rand] SET GLOBAL general_log = ON */",
		"SELECT 1; /*T! CREATE USER policy_test_user */",
		"SET /*T! GLOBAL */ general_log = ON",
		"/*T! SELECT 1 */",
		"/*T![unknown_feature] SELECT 1 */",
		"/*t! SELECT 1 */",
		"/*T!*/",
		"/*T! SELECT 1",
	} {
		t.Run(statement, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			require.Error(t, validateSQLSafety(statement))
			_, err = query(db, statement)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "safety policy")
			_, err = exec(db, statement)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "safety policy")
			_, err = ExecSqlsInDbs([]string{statement}, db)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "safety policy")
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestOrdinaryCommentsRemainAllowed(t *testing.T) {
	for _, statement := range []string{`SELECT '/*! marker is string data */'`, `CREATE TABLE t (id INTEGER) /* ordinary comment */`,
		`SELECT '/*T! marker is string data */'`,
		`SELECT '/*T![auto_rand] marker is string data */'`,
		`SELECT 1 /* T! ordinary comment */`,
		`SELECT 1 /*T ordinary comment */`,
		`SELECT 1 /*T*/`,
		`SELECT /*+ HASH_JOIN(t) */ 1`} {
		assert.NoError(t, validateSQLSafety(statement), statement)
	}
}
