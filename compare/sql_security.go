package compare

import (
	"fmt"
	"strings"
)

var blockedSQLKeywords = map[string]bool{
	"ATTACH":                    true,
	"BACKUP":                    true,
	"CALL":                      true,
	"COPY":                      true,
	"CONNECTION":                true,
	"FLUSH":                     true,
	"KILL":                      true,
	"RESET":                     true,
	"DETACH":                    true,
	"DO":                        true,
	"EXECUTE":                   true,
	"GRANT":                     true,
	"PREPARE":                   true,
	"PRAGMA":                    true,
	"RESTORE":                   true,
	"REVOKE":                    true,
	"SHUTDOWN":                  true,
	"USE":                       true,
	"VACUUM":                    true,
	"UNICODE_QUOTED_IDENTIFIER": true,
	"UNTERMINATED_COMMENT":      true,
	"UNTERMINATED_DOLLAR_QUOTE": true,
	"EXECUTABLE_COMMENT":        true,
}

var blockedSQLPairs = map[string]bool{
	"CHANGE MASTER":      true,
	"CHANGE REPLICATION": true,
	"ENGINE FEDERATED":   true,
	"MYSQL .":            true,
	"ALTER EVENT":        true,
	"ALTER ROLE":         true,
	"ALTER SCHEMA":       true,
	"ALTER DATABASE":     true,
	"ALTER GROUP":        true,
	"ALTER FUNCTION":     true,
	"ALTER INSTANCE":     true,
	"ALTER PROCEDURE":    true,
	"ALTER SERVER":       true,
	"ALTER SYSTEM":       true,
	"ALTER USER":         true,
	"CREATE DATABASE":    true,
	"CREATE EVENT":       true,
	"CREATE EXTENSION":   true,
	"CREATE FUNCTION":    true,
	"CREATE LANGUAGE":    true,
	"CREATE PROCEDURE":   true,
	"CREATE ROLE":        true,
	"CREATE SERVER":      true,
	"CREATE TRIGGER":     true,
	"CREATE USER":        true,
	"DROP DATABASE":      true,
	"DROP SCHEMA":        true,
	"DROP EVENT":         true,
	"DROP EXTENSION":     true,
	"DROP FUNCTION":      true,
	"DROP GROUP":         true,
	"DROP LANGUAGE":      true,
	"DROP PROCEDURE":     true,
	"DROP ROLE":          true,
	"DROP SERVER":        true,
	"DROP TRIGGER":       true,
	"DROP USER":          true,
	"INTO DUMPFILE":      true,
	"INTO OUTFILE":       true,
	"LOAD DATA":          true,
	"LOAD XML":           true,
	"RENAME USER":        true,
	"SET GLOBAL":         true,
	"SET PASSWORD":       true,
	"SET PERSIST":        true,
	"SET PERSIST_ONLY":   true,
	"SET ROLE":           true,

	"INSTALL COMPONENT":   true,
	"INSTALL PLUGIN":      true,
	"UNINSTALL COMPONENT": true,
	"UNINSTALL PLUGIN":    true,
}

var blockedSQLTriples = map[string]bool{
	"SET LOCAL ROLE":            true,
	"SET SESSION AUTHORIZATION": true,
	"SET SESSION ROLE":          true,
}

var blockedSQLSetTokens = map[string]bool{
	"GLOBAL":        true,
	"PERSIST":       true,
	"PERSIST_ONLY":  true,
	"PASSWORD":      true,
	"ROLE":          true,
	"AUTHORIZATION": true,
}

var blockedSQLFunctions = map[string]bool{
	"DBLINK":              true,
	"DBLINK_CONNECT":      true,
	"DBLINK_CONNECT_U":    true,
	"DBLINK_EXEC":         true,
	"DBLINK_SEND_QUERY":   true,
	"LOAD_EXTENSION":      true,
	"LOAD_FILE":           true,
	"LO_EXPORT":           true,
	"LO_GET":              true,
	"LO_IMPORT":           true,
	"LO_PUT":              true,
	"PG_READ_BINARY_FILE": true,
	"PG_READ_FILE":        true,
	"PG_LS_DIR":           true,
	"PG_LS_WALDIR":        true,
	"PG_STAT_FILE":        true,
	"PG_FILE_WRITE":       true,
	"PG_WRITE_FILE":       true,
	"SYS_EVAL":            true,
	"SYS_EXEC":            true,

	"PG_LS_LOGDIR":            true,
	"PG_LS_TMPDIR":            true,
	"PG_LS_ARCHIVE_STATUSDIR": true,
	"PG_SLEEP":                true,
	"PG_SLEEP_FOR":            true,
	"PG_SLEEP_UNTIL":          true,
	"SET_CONFIG":              true,

	// XML mappings execute SQL or resolve object names hidden in literal arguments.
	"QUERY_TO_XML":                  true,
	"QUERY_TO_XMLSCHEMA":            true,
	"QUERY_TO_XML_AND_XMLSCHEMA":    true,
	"TABLE_TO_XML":                  true,
	"TABLE_TO_XMLSCHEMA":            true,
	"TABLE_TO_XML_AND_XMLSCHEMA":    true,
	"SCHEMA_TO_XML":                 true,
	"SCHEMA_TO_XMLSCHEMA":           true,
	"SCHEMA_TO_XML_AND_XMLSCHEMA":   true,
	"DATABASE_TO_XML":               true,
	"DATABASE_TO_XMLSCHEMA":         true,
	"DATABASE_TO_XML_AND_XMLSCHEMA": true,
	"CURSOR_TO_XML":                 true,
	"CURSOR_TO_XMLSCHEMA":           true,
}

// Reject references conservatively, including reads that could expose credentials.
var blockedSQLCatalogs = map[string]bool{
	"PG_AUTHID":       true,
	"PG_AUTH_MEMBERS": true,
	"PG_SHADOW":       true,
}

type sqlQuoteMode int

const (
	sqlQuoteStandard sqlQuoteMode = iota
	sqlQuoteBackslash
	sqlQuoteMySQLANSI
	sqlQuotePostgres
	sqlQuotePostgresBackslash
	sqlQuoteSQLite
)

func validateSQLSafety(statement string) error {
	// Drivers disagree on quotes and line comments; every reading must be safe.
	modes := []sqlQuoteMode{sqlQuoteStandard, sqlQuoteBackslash, sqlQuoteMySQLANSI, sqlQuotePostgres, sqlQuotePostgresBackslash}
	// SQLite also differs from the standard pass when a line comment contains CR.
	if strings.ContainsAny(statement, "[\r") {
		modes = append(modes, sqlQuoteSQLite)
	}
	for _, mode := range modes {
		for _, mysqlComments := range []bool{false, true} {
			if mode == sqlQuoteSQLite && mysqlComments {
				continue
			}
			tokens := sqlSecurityTokens(statement, mode, mysqlComments)
			setStatement := false
			for i, token := range tokens {
				if i == 0 || tokens[i-1] == ";" {
					setStatement = token == "SET"
				}
				// Scope keywords can appear on any assignment in a SET statement.
				if setStatement && blockedSQLSetTokens[token] {
					return fmt.Errorf("SQL statement blocked by safety policy: SET %s operation", token)
				}
				if token == "CREATE" && (i == 0 || tokens[i-1] == ";") && !allowedCreateStatement(tokens[i:]) {
					return fmt.Errorf("SQL statement blocked by safety policy: CREATE operation")
				}
				if blockedSQLKeywords[token] || blockedSQLFunctions[token] || blockedSQLCatalogs[token] {
					return fmt.Errorf("SQL statement blocked by safety policy: %s operation", token)
				}
				if i+1 < len(tokens) {
					pair := token + " " + tokens[i+1]
					if blockedSQLPairs[pair] {
						return fmt.Errorf("SQL statement blocked by safety policy: %s operation", pair)
					}
				}
				if i+2 < len(tokens) {
					triple := token + " " + tokens[i+1] + " " + tokens[i+2]
					if blockedSQLTriples[triple] {
						return fmt.Errorf("SQL statement blocked by safety policy: %s operation", triple)
					}
				}
			}
			if err := validateSQLAuthorization(sqlSecurityTokens(statement, mode, mysqlComments, true)); err != nil {
				return err
			}
		}
	}
	return nil
}

func allowedCreateStatement(tokens []string) bool {
	allowedPrefixes := [][]string{
		{"CREATE", "TABLE"},
		{"CREATE", "TEMPORARY", "TABLE"},
		{"CREATE", "INDEX"},
		{"CREATE", "UNIQUE", "INDEX"},
		{"CREATE", "VIEW"},
		{"CREATE", "OR", "REPLACE", "VIEW"},
	}
	for _, prefix := range allowedPrefixes {
		if len(tokens) >= len(prefix) {
			matched := true
			for i := range prefix {
				if tokens[i] != prefix[i] {
					matched = false
					break
				}
			}
			if matched {
				return true
			}
		}
	}
	return false
}

// sqlSecurityTokens returns unquoted SQL words. Ordinary comments and quoted
// values are ignored; version-dependent executable comments are rejected.
func sqlSecurityTokens(statement string, mode sqlQuoteMode, mysqlComments bool, syntax ...bool) []string {
	keepSyntax := len(syntax) > 0 && syntax[0]
	var tokens []string
	for offset := 0; offset < len(statement); {
		if (statement[offset] == 'U' || statement[offset] == 'u') && offset+2 < len(statement) &&
			statement[offset+1] == '&' && statement[offset+2] == '"' {
			tokens = append(tokens, "UNICODE_QUOTED_IDENTIFIER")
			offset = skipSQLQuoted(statement, offset+2, '"', mode == sqlQuoteBackslash)
			continue
		}
		switch statement[offset] {
		case '\'':
			// PostgreSQL E-strings always use backslash escapes, even beside ordinary strings.
			escapeString := (mode == sqlQuotePostgres || mode == sqlQuotePostgresBackslash) && offset > 0 && (statement[offset-1] == 'E' || statement[offset-1] == 'e') &&
				(offset == 1 || !isSQLWordByte(statement[offset-2]))
			end := skipSQLQuoted(statement, offset, statement[offset], mode == sqlQuoteBackslash || mode == sqlQuoteMySQLANSI || mode == sqlQuotePostgresBackslash || escapeString)
			// MySQL accepts a string literal as the storage engine name.
			if end > offset+1 && len(tokens) > 0 && tokens[len(tokens)-1] == "ENGINE" &&
				isSQLFederatedEngineName(statement[offset+1:end-1]) {
				tokens = append(tokens, "FEDERATED")
			}
			offset = end
		case '"', '`':
			// MySQL escapes double-quoted strings, but never backtick or ANSI_QUOTES identifiers.
			end := skipSQLQuoted(statement, offset, statement[offset], statement[offset] == '"' && mode == sqlQuoteBackslash)
			if keepSyntax && end > offset+1 {
				tokens = append(tokens, "\""+statement[offset+1:end-1])
				offset = end
				continue
			}
			if end > offset+1 && len(tokens) > 0 && tokens[len(tokens)-1] == "ENGINE" &&
				isSQLFederatedEngineName(statement[offset+1:end-1]) {
				tokens = append(tokens, "FEDERATED")
				offset = end
				continue
			}
			if end > offset+1 {
				identifierMode := mode
				if mode == sqlQuoteSQLite {
					identifierMode = sqlQuoteStandard
				}
				for _, token := range sqlSecurityTokens(statement[offset+1:end-1], identifierMode, mysqlComments, syntax...) {
					// Quoted content cannot introduce a statement boundary.
					if token != ";" {
						tokens = append(tokens, token)
					}
				}
			}
			offset = end
		case '[':
			if mode != sqlQuoteSQLite {
				offset++
				continue
			}
			// SQLite ends a bracket identifier at the first closing bracket.
			start := offset + 1
			length := strings.IndexByte(statement[start:], ']')
			if length < 0 {
				// SQLite cannot parse past this invalid token. Other dialect passes still run.
				return tokens
			}
			name := strings.ToUpper(statement[start : start+length])
			if keepSyntax {
				tokens = append(tokens, "\""+statement[start:start+length])
				offset = start + length + 1
				continue
			}
			if blockedSQLFunctions[name] || blockedSQLCatalogs[name] || allowedSQLCalls[name] || name == "MYSQL" {
				tokens = append(tokens, name)
			} else {
				tokens = append(tokens, "[]")
			}
			offset = start + length + 1
		case ';':
			tokens = append(tokens, ";")
			offset++
		case '(', ')', ',', '=', '+', '*', '%', '<', '>', '!', '|', '&', ':', '?', '~', '@':
			if keepSyntax {
				tokens = append(tokens, string(statement[offset]))
			}
			offset++
		case '.':
			// Preserve qualification when checking protected system schemas.
			tokens = append(tokens, ".")
			offset++
		case '#':
			if mysqlComments {
				offset = skipSQLLine(statement, offset+1, false)
			} else {
				if keepSyntax {
					tokens = append(tokens, "#")
				}
				offset++
			}
		case '-':
			if offset+1 < len(statement) && statement[offset+1] == '-' &&
				(!mysqlComments || offset+2 < len(statement) &&
					(statement[offset+2] <= ' ' || statement[offset+2] == 0x7f)) {
				// MySQL and SQLite end line comments at LF; PostgreSQL accepts CR too.
				offset = skipSQLLine(statement, offset+2, !mysqlComments && mode != sqlQuoteSQLite)
			} else {
				if keepSyntax {
					tokens = append(tokens, "-")
				}
				offset++
			}
		case '/':
			if offset+1 < len(statement) && statement[offset+1] == '*' {
				end := skipSQLBlockComment(statement, offset, mode == sqlQuotePostgres || mode == sqlQuotePostgresBackslash)
				if end < 0 {
					return append(tokens, "UNTERMINATED_COMMENT")
				}
				contentStart := offset + 2
				contentEnd := end - 2
				// MySQL, MariaDB and TiDB may execute the body depending on flavour, version and features.
				if contentStart < contentEnd && (statement[contentStart] == '!' ||
					contentStart+1 < contentEnd && (statement[contentStart] == 'M' || statement[contentStart] == 'm' ||
						statement[contentStart] == 'T' || statement[contentStart] == 't') && statement[contentStart+1] == '!') {
					return append(tokens, "EXECUTABLE_COMMENT")
				}
				offset = end
			} else {
				if keepSyntax {
					tokens = append(tokens, "/")
				}
				offset++
			}
		case '$':
			if mode == sqlQuotePostgres || mode == sqlQuotePostgresBackslash {
				if delimiter := sqlDollarQuoteDelimiter(statement[offset:]); delimiter != "" {
					bodyStart := offset + len(delimiter)
					end := strings.Index(statement[bodyStart:], delimiter)
					if end < 0 {
						return append(tokens, "UNTERMINATED_DOLLAR_QUOTE")
					}
					offset = bodyStart + end + len(delimiter)
					continue
				}
			}
			fallthrough
		default:
			if isSQLWordByte(statement[offset]) {
				start := offset
				for offset < len(statement) && isSQLWordByte(statement[offset]) {
					offset++
				}
				name := statement[start:offset]
				if keepSyntax && strings.IndexFunc(name, func(char rune) bool { return char >= 0x80 }) >= 0 {
					tokens = append(tokens, "\x00"+name)
				} else {
					tokens = append(tokens, strings.ToUpper(name))
				}
			} else {
				offset++
			}
		}
	}
	return tokens
}

func skipSQLQuoted(statement string, offset int, quote byte, backslashEscapes bool) int {
	for offset++; offset < len(statement); offset++ {
		if backslashEscapes && statement[offset] == '\\' {
			offset++
			continue
		}
		if statement[offset] == quote {
			if offset+1 < len(statement) && statement[offset+1] == quote {
				offset++
				continue
			}
			return offset + 1
		}
	}
	return len(statement)
}

func isSQLFederatedEngineName(name string) bool {
	// Conservatively cover MySQL escape readings without decoding other literals.
	return strings.EqualFold(strings.ReplaceAll(name, "\\", ""), "FEDERATED")
}

func skipSQLLine(statement string, offset int, stopAtCR bool) int {
	for offset < len(statement) && statement[offset] != '\n' && (!stopAtCR || statement[offset] != '\r') {
		offset++
	}
	return offset
}

func isSQLWordByte(char byte) bool {
	return char == '_' || char == '$' || char >= 'a' && char <= 'z' ||
		char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char >= 0x80
}

// Dollar-quote tags follow identifier rules, excluding '$' within the tag.
func sqlDollarQuoteDelimiter(statement string) string {
	for i := 1; i < len(statement); i++ {
		c := statement[i]
		if c == '$' {
			return statement[:i+1]
		}
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c >= 0x80 || i > 1 && c >= '0' && c <= '9') {
			break
		}
	}
	return ""
}

// PostgreSQL nests block comments; other dialects stop at the first terminator.
func skipSQLBlockComment(statement string, offset int, nested bool) int {
	depth := 1
	for offset += 2; offset+1 < len(statement); {
		if statement[offset] == '/' && statement[offset+1] == '*' && nested {
			depth++
			offset += 2
		} else if statement[offset] == '*' && statement[offset+1] == '/' {
			depth--
			offset += 2
			if depth == 0 {
				return offset
			}
		} else {
			offset++
		}
	}
	return -1
}

// ValidateSQLSafety applies the SQL execution policy to generated SQL, including scripts.
func ValidateSQLSafety(statement string) error {
	return validateSQLSafety(statement)
}
