package state_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"idp-web/internal/pgtest"
)

// What a column can say about a person (ADR-0001 D35). There are these three classes and no fourth: a column that would need another one
// (a subject, a name, a digest that nothing deletes) is a reason to give idp-web an erasure, not to add a class here.
const (
	perTenant    = "per tenant"             // a tenant's own figure: no member in it
	expiringHash = "a hash that expires"    // a row found by the SHA-256 of tenant/sub, or part of one; the sweep deletes it 60 to 70 minutes after its last use
	noPerson     = "nothing about a person" // the schema's own bookkeeping
)

// columns is every column of every table that the migrations make.
var columns = map[string]string{
	"daily_usage.tenant": perTenant,
	"daily_usage.day":    perTenant,
	"daily_usage.kind":   perTenant,
	"daily_usage.used":   perTenant,

	"source_callers.caller":    expiringHash,
	"source_callers.next":      expiringHash,
	"source_callers.last_used": expiringHash,

	"source_numbers.caller":    expiringHash, // goes with the row of source_callers (ON DELETE CASCADE)
	"source_numbers.address":   expiringHash,
	"source_numbers.n":         expiringHash,
	"source_numbers.last_used": expiringHash,

	"schema_migrations.version":    noPerson,
	"schema_migrations.name":       noPerson,
	"schema_migrations.applied_at": noPerson,
}

// idp-web has nothing to erase when a member leaves, because of what its columns are (ADR-0001 D35). This holds that conclusion: a column that
// a later migration adds is not on the list, fails here, and whoever adds it has to say which class it is.
//
// It holds COLUMNS ONLY. It does not see what is written into a column of a listed name, what the process keeps in memory (the limiter's
// keys and, without a database, the numbering hold tenant/sub in clear), nor the audit lines (the query, the address, and a hash that whoever
// knows the tenant and the subject can match): D35 lists those.
//
// It asks the database that the migrations made, not their text: what counts is what is there after all of them, ALTER and DROP included.
func TestEveryColumnIsListedWithWhatItSaysAboutAPerson(t *testing.T) {
	owner, _ := pgtest.Scratch(t)
	conn, err := pgx.Connect(context.Background(), owner)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	rows, err := conn.Query(context.Background(), `SELECT CASE WHEN n.nspname = 'public' THEN '' ELSE n.nspname || '.' END || c.relname || '.' || a.attname
FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r', 'p', 'v', 'm', 'f') AND a.attnum > 0 AND NOT a.attisdropped AND n.nspname <> 'information_schema' AND n.nspname NOT LIKE 'pg\_%' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range found {
		seen[c] = true
		switch columns[c] {
		case perTenant, expiringHash, noPerson:
		default:
			t.Errorf("%s is not on the list: say what it holds about a person (ADR-0001 D35); if it is a person, idp-web needs an erasure", c)
		}
	}
	for c := range columns {
		if !seen[c] {
			t.Errorf("%s is on the list and not in the database", c)
		}
	}
}
