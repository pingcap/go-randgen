package main

import (
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOfflineSQLCommandsRejectBlockedOutput(t *testing.T) {
	dir, err := ioutil.TempDir("", "randgen-sql-output")
	require.NoError(t, err)
	defer os.RemoveAll(dir)

	grammar := filepath.Join(dir, "test.yy")
	require.NoError(t, ioutil.WriteFile(grammar, []byte("query:\n    PRAGMA\n"), 0600))

	for _, tc := range []struct {
		name     string
		args     []string
		suffixes []string
	}{
		{"combined", []string{"gentest"}, []string{".sql"}},
		{"split", []string{"gentest", "-B"}, []string{".data.sql", ".rand.sql"}},
		{"metadata", []string{"gensql", "--dbms", "sqlite3", "--dsn", ":memory:"}, []string{".rand.sql"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reInitCmd()
			output := filepath.Join(dir, tc.name)
			args := append(tc.args, "-Y", grammar, "-Q", "1", "-O", output)
			_, err := executeCommand(rootCmd, args...)
			assert.EqualError(t, err, "SQL statement blocked by safety policy: PRAGMA operation")
			for _, suffix := range tc.suffixes {
				_, err := os.Stat(output + suffix)
				assert.True(t, os.IsNotExist(err), "unexpected SQL artifact: %s", suffix)
			}

			const existing = "SELECT 1;"
			for _, suffix := range tc.suffixes {
				require.NoError(t, ioutil.WriteFile(output+suffix, []byte(existing), 0600))
			}
			reInitCmd()
			_, err = executeCommand(rootCmd, args...)
			require.Error(t, err)
			for _, suffix := range tc.suffixes {
				content, err := ioutil.ReadFile(output + suffix)
				require.NoError(t, err)
				assert.Equal(t, existing, string(content))
			}
		})
	}
}

func TestOfflineSQLValidatesRenderedPostgresOutput(t *testing.T) {
	dir, err := ioutil.TempDir("", "randgen-sql-output")
	require.NoError(t, err)
	defer os.RemoveAll(dir)

	grammar := filepath.Join(dir, "test.yy")
	require.NoError(t, ioutil.WriteFile(grammar, []byte("query:\n    SELECT \"PRAGMA\"\n"), 0600))
	output := filepath.Join(dir, "allowed")

	reInitCmd()
	_, err = executeCommand(rootCmd, "gentest", "-B", "--skip-zz", "--dbms", "postgres",
		"-Y", grammar, "-Q", "1", "-O", output)
	require.NoError(t, err)
	sql, err := ioutil.ReadFile(output + ".rand.sql")
	require.NoError(t, err)
	assert.Equal(t, "SELECT 'PRAGMA';", string(sql))
}

func TestOfflineSQLRejectsPrivilegedEquivalents(t *testing.T) {
	dir, err := ioutil.TempDir("", "randgen-sql-policy")
	require.NoError(t, err)
	defer os.RemoveAll(dir)

	existing := filepath.Join(dir, "existing.sql")
	const original = "SELECT 1;"
	require.NoError(t, ioutil.WriteFile(existing, []byte(original), 0600))
	output := filepath.Join(dir, "new.sql")
	for _, statement := range []string{
		"SELECT * FROM mysql.user",
		"/*T! CREATE USER policy_test_user */",
		"SELECT 1; /*T![auto_rand] SET GLOBAL general_log = ON */",
		"SELECT policy_test_function()",
		"SELECT * FROM pg_catalog.pg_authid",
		"SELECT set_config",
		"SELECT pg_catalog.query_to_xml('SELECT 1', false, false, '')",
		"CREATE TABLE sample (id INT) ENGINE='FEDERATED'",
		"SET @first = 1, GLOBAL policy_test_option = DEFAULT",
		"SET @first = 1, @@global.policy_test_option = DEFAULT",
	} {
		err := writeSQLArtifacts(
			sqlArtifact{path: existing, sql: "SELECT 2;"},
			sqlArtifact{path: output, sql: statement},
		)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "blocked by safety policy")
		content, err := ioutil.ReadFile(existing)
		require.NoError(t, err)
		assert.Equal(t, original, string(content))
		_, err = os.Stat(output)
		assert.True(t, os.IsNotExist(err))
	}
}

func TestSQLArtifactsRejectClientSyntax(t *testing.T) {
	dir, err := ioutil.TempDir("", "randgen-client-syntax")
	require.NoError(t, err)
	defer os.RemoveAll(dir)
	existing := filepath.Join(dir, "existing.sql")
	output := filepath.Join(dir, "new.sql")
	const original = "SELECT 1;"
	require.NoError(t, ioutil.WriteFile(existing, []byte(original), 0600))

	statements := []string{
		`\p`, `SELECT 1;\p`, `SELECT '\p'`, `SELECT "\p"`, "SELECT `\\p`",
		`SELECT $$\p$$`, "-- \\p\nSELECT 1", `/* \p */ SELECT 1`,
		`/*+ \p */ SELECT 1`, `SELECT 'escaped\nvalue'`, `SELECT 'C:\data'`,
		".policy_test", " \t.policy_test", "SELECT 1;\n.policy_test",
		"SELECT 1;\r\n \t.policy_test", "SELECT 1;\n\v\f.policy_test",
		"SELECT 'first\n.policy_test'", "/*\n.policy_test\n*/ SELECT 1",
	}
	for _, command := range []string{
		"system", "source", "pager", "tee", "connect", "edit", "delimiter", "charset", "ssl_session_data_print",
	} {
		for _, prefix := range []string{"", " \t", "SELECT 1;", "SELECT 1;\n", "SELECT 1;\r\n", "SELECT 1;\v\f"} {
			statements = append(statements, prefix+command+" inert_token")
		}
		statements = append(statements, strings.ToUpper(command)+";", "SELECT '"+command+"'", "/* "+command+" */ SELECT 1")
	}
	for _, statement := range statements {
		t.Run(statement, func(t *testing.T) {
			err := writeSQLArtifacts(sqlArtifact{path: existing, sql: "SELECT 2;"}, sqlArtifact{path: output, sql: statement})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "SQL artifact blocked by safety policy")
			assert.NotContains(t, err.Error(), "inert_token")
			content, err := ioutil.ReadFile(existing)
			require.NoError(t, err)
			assert.Equal(t, original, string(content))
			_, err = os.Stat(output)
			assert.True(t, os.IsNotExist(err))
		})
	}
	require.NoError(t, writeSQLArtifacts(sqlArtifact{path: output, sql: "SELECT .5, system_value, source_id, 'teetime' FROM test_table;"}))
}

func TestOfflineSQLCommandsRejectClientSyntax(t *testing.T) {
	dir, err := ioutil.TempDir("", "randgen-client-output")
	require.NoError(t, err)
	defer os.RemoveAll(dir)
	grammar := filepath.Join(dir, "test.yy")
	for _, statement := range []string{`SELECT "\p"`, "source inert_token", ".policy_test"} {
		require.NoError(t, ioutil.WriteFile(grammar, []byte("query:\n    "+statement+"\n"), 0600))
		for _, tc := range []struct {
			name     string
			args     []string
			suffixes []string
		}{
			{"combined", []string{"gentest"}, []string{".sql"}},
			{"split", []string{"gentest", "-B"}, []string{".data.sql", ".rand.sql"}},
			{"skip-zz", []string{"gentest", "-B", "--skip-zz"}, []string{".rand.sql"}},
			{"postgres", []string{"gentest", "-B", "--skip-zz", "--dbms", "postgres"}, []string{".rand.sql"}},
			{"metadata", []string{"gensql", "--dbms", "sqlite3", "--dsn", ":memory:"}, []string{".rand.sql"}},
		} {
			t.Run(statement+"/"+tc.name, func(t *testing.T) {
				output := filepath.Join(dir, tc.name)
				for _, suffix := range tc.suffixes {
					require.NoError(t, ioutil.WriteFile(output+suffix, []byte("SELECT 1;"), 0600))
				}
				reInitCmd()
				_, err := executeCommand(rootCmd, append(tc.args, "-Y", grammar, "-Q", "1", "-O", output)...)
				require.Error(t, err)
				assert.Contains(t, err.Error(), "SQL artifact blocked by safety policy")
				for _, suffix := range tc.suffixes {
					content, err := ioutil.ReadFile(output + suffix)
					require.NoError(t, err)
					assert.Equal(t, "SELECT 1;", string(content))
				}
			})
		}
	}
}

func TestSQLArtifactsArePrivateAndExclusive(t *testing.T) {
	dir, err := ioutil.TempDir("", "randgen-private-output")
	require.NoError(t, err)
	defer os.RemoveAll(dir)
	output := filepath.Join(dir, "new.sql")
	require.NoError(t, writeSQLArtifacts(sqlArtifact{path: output, sql: "SELECT 1;"}))
	info, err := os.Stat(output)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), info.Mode().Perm())
	require.Error(t, writeSQLArtifacts(sqlArtifact{path: output, sql: "SELECT 2;"}))
	content, err := ioutil.ReadFile(output)
	require.NoError(t, err)
	assert.Equal(t, "SELECT 1;", string(content))

	for _, targetExists := range []bool{false, true} {
		t.Run(fmt.Sprint(targetExists), func(t *testing.T) {
			target := filepath.Join(dir, fmt.Sprintf("target-%t.sql", targetExists))
			if targetExists {
				require.NoError(t, ioutil.WriteFile(target, []byte("SELECT 3;"), 0600))
			}
			link := target + ".link"
			require.NoError(t, os.Symlink(target, link))
			require.Error(t, writeSQLArtifacts(sqlArtifact{path: link, sql: "SELECT 4;"}))
			linked, err := os.Readlink(link)
			require.NoError(t, err)
			assert.Equal(t, target, linked)
			content, err := ioutil.ReadFile(target)
			if targetExists {
				require.NoError(t, err)
				assert.Equal(t, "SELECT 3;", string(content))
			} else {
				assert.True(t, os.IsNotExist(err))
			}
		})
	}
}

func TestSQLArtifactsReserveAllPathsBeforeWriting(t *testing.T) {
	dir, err := ioutil.TempDir("", "randgen-split-output")
	require.NoError(t, err)
	defer os.RemoveAll(dir)
	first := filepath.Join(dir, "test.data.sql")
	second := filepath.Join(dir, "test.rand.sql")
	require.NoError(t, ioutil.WriteFile(second, []byte("SELECT 1;"), 0600))
	artifacts := []sqlArtifact{{path: first, sql: "SELECT 2;"}, {path: second, sql: "SELECT 3;"}}
	require.Error(t, writeSQLArtifacts(artifacts...))
	_, err = os.Stat(first)
	assert.True(t, os.IsNotExist(err))
	content, err := ioutil.ReadFile(second)
	require.NoError(t, err)
	assert.Equal(t, "SELECT 1;", string(content))
	require.NoError(t, os.Remove(second))
	require.NoError(t, writeSQLArtifacts(artifacts...))
	for _, artifact := range artifacts {
		content, err := ioutil.ReadFile(artifact.path)
		require.NoError(t, err)
		assert.Equal(t, artifact.sql, string(content))
		info, err := os.Stat(artifact.path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0600), info.Mode().Perm())
	}
}

func TestSQLArtifactsConcurrentWriters(t *testing.T) {
	dir, err := ioutil.TempDir("", "randgen-concurrent-output")
	require.NoError(t, err)
	defer os.RemoveAll(dir)
	first := filepath.Join(dir, "test.data.sql")
	second := filepath.Join(dir, "test.rand.sql")
	start := make(chan struct{})
	results := make(chan error, 8)
	for i := 0; i < cap(results); i++ {
		go func(i int) {
			<-start
			sql := fmt.Sprintf("SELECT %d;", i)
			results <- writeSQLArtifacts(sqlArtifact{path: first, sql: sql}, sqlArtifact{path: second, sql: sql})
		}(i)
	}
	close(start)
	successes := 0
	for i := 0; i < cap(results); i++ {
		if <-results == nil {
			successes++
		}
	}
	require.Equal(t, 1, successes)
	firstSQL, err := ioutil.ReadFile(first)
	require.NoError(t, err)
	secondSQL, err := ioutil.ReadFile(second)
	require.NoError(t, err)
	assert.Equal(t, string(firstSQL), string(secondSQL))
}
