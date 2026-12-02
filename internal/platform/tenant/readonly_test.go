package tenant_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pdb "altalune.id/openwa/internal/platform/db"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/testutil/pgtest"
)

// SECURITY: a support visit's transactions are READ ONLY at both entry points, so no store write can reach the database during a visit.
func TestSupport_ReadOnlyTxRefusesWrite(t *testing.T) {
	h := pgtest.New(t)
	sqlDB := h.OpenDB(t)
	pc := tenant.NewPgConn(sqlDB)
	write := func(ctx context.Context) error {
		tx, _ := pdb.CurrentTx(ctx)
		_, err := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS "+h.Schema+".ro_probe (id int)")
		return err
	}
	readOnly := tenant.Context{OrgID: uuid.New(), ReadOnly: true}

	refused := func(err error) {
		t.Helper()
		var pgErr *pgconn.PgError
		require.True(t, errors.As(err, &pgErr), "want a Postgres refusal, got %T: %v", err, err)
		assert.Equal(t, "25006", pgErr.Code)
	}
	refused(tenant.RunInTx(t.Context(), pc, readOnly, write))
	refused(pdb.RunInTx(tenant.Into(t.Context(), readOnly), pdb.Pool{W: sqlDB, R: sqlDB}, write))
	assert.True(t, tenant.SupportVisit(tenant.Into(t.Context(), readOnly)))

	require.NoError(t, tenant.RunInTx(t.Context(), pc, tenant.Context{OrgID: uuid.New()}, write), "an ordinary scope still writes")
	assert.False(t, tenant.SupportVisit(tenant.Into(t.Context(), tenant.Context{OrgID: uuid.New()})))
}

// SECURITY: a scope rebuilt from a visit's context stays read-only, so no later tenant.Into can open a writable transaction.
func TestSupport_ReadOnlyIsSticky(t *testing.T) {
	visit := tenant.Into(t.Context(), tenant.Context{OrgID: uuid.New(), ReadOnly: true})
	rebuilt := tenant.Into(visit, tenant.Context{OrgID: uuid.New(), UserID: uuid.New()})
	assert.True(t, tenant.SupportVisit(rebuilt))
	assert.True(t, pdb.ReadOnly(tenant.WithProject(rebuilt, uuid.New())))
}
