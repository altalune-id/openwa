package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/db"
	"altalune.id/openwa/internal/platform/tenant"
)

func newAdminCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "admin",
		Short:   "Operator tasks on this deployment's database",
		GroupID: "runtime",
	}
	cmd.AddCommand(newAdminLimitsCmd())
	return cmd
}

func newAdminLimitsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "limits",
		Short: "List and change plan limits and per-subject overrides",
	}
	cmd.AddCommand(newAdminLimitsListCmd(), newAdminLimitsSetCmd(), newAdminLimitsUnsetCmd())
	return cmd
}

type limitTarget struct {
	plan, org, user, project string
}

func (f *limitTarget) bind(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.plan, "plan", limits.DefaultPlan, "plan whose limit to change, when no subject is named")
	cmd.Flags().StringVar(&f.org, "org", "", "org slug to override")
	cmd.Flags().StringVar(&f.user, "user", "", "user email to override")
	cmd.Flags().StringVar(&f.project, "project", "", "project id to override")
	cmd.MarkFlagsMutuallyExclusive("org", "user", "project")
}

func (f limitTarget) kind() limits.SubjectKind {
	switch {
	case f.org != "":
		return limits.SubjectOrg
	case f.user != "":
		return limits.SubjectUser
	case f.project != "":
		return limits.SubjectProject
	default:
		return ""
	}
}

type adminDB struct {
	conn   *sql.DB
	cfg    db.DBConfig
	limits *limits.Service
}

func openAdminDB(cmd *cobra.Command) (*adminDB, error) {
	cfg, err := withCfg(cmd)
	if err != nil {
		return nil, err
	}
	conn, migCfg, err := openMigratorDB(cmd.Context(), cfg)
	if err != nil {
		return nil, err
	}
	store := limits.NewStore(migCfg.DB, db.Pool{W: conn, R: conn})
	return &adminDB{conn: conn, cfg: migCfg.DB, limits: limits.NewService(store, cfg.Mode)}, nil
}

func (a *adminDB) lookup(ctx context.Context, table, column, value string) (uuid.UUID, error) {
	q := "SELECT id FROM " + a.cfg.Schema + "." + a.cfg.TablePrefix + table + " WHERE " + column + " = $1" //nolint:gosec // G202: table and column are fixed by the caller, never input
	var id uuid.UUID
	if err := a.conn.QueryRowContext(ctx, q, value).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return uuid.Nil, &UnknownSubjectError{Kind: table, Value: value}
		}
		return uuid.Nil, fmt.Errorf("admin limits: %s %q: %w", table, value, err)
	}
	return id, nil
}

// SECURITY: an operator write and its audit row commit together, in the system org's log, with the system as the actor.
func (a *adminDB) audited(ctx context.Context, e audit.Event, write func(ctx context.Context) error) error {
	var sysID uuid.UUID
	q := "SELECT id FROM " + a.cfg.Schema + "." + a.cfg.TablePrefix + "orgs WHERE system ORDER BY created_at, id LIMIT 1" //nolint:gosec // G202: schema and prefix come from config, never input
	if err := a.conn.QueryRowContext(ctx, q).Scan(&sysID); err != nil {
		return &NoSystemOrgError{Cause: err}
	}
	pc := tenant.NewPgConn(a.conn)
	rec := audit.NewRecorder(a.cfg, db.Pool{W: a.conn, R: a.conn}, pc)
	return audit.Recording{UoW: tenant.NewUnitOfWork(pc), Rec: rec}.Do(tenant.Into(ctx, tenant.Context{OrgID: sysID}), func(ctx context.Context) (audit.Event, error) {
		return e, write(ctx)
	})
}

func (a *adminDB) subject(ctx context.Context, t limitTarget) (*limits.Subject, error) {
	var (
		id  uuid.UUID
		err error
	)
	switch t.kind() {
	case limits.SubjectOrg:
		id, err = a.lookup(ctx, "orgs", "slug", t.org)
	case limits.SubjectUser:
		id, err = a.lookup(ctx, "users", "email", strings.ToLower(strings.TrimSpace(t.user)))
	case limits.SubjectProject:
		pid, perr := uuid.Parse(t.project)
		if perr != nil {
			return nil, &UnknownSubjectError{Kind: "projects", Value: t.project}
		}
		id, err = a.lookup(ctx, "projects", "id", pid.String())
	default:
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &limits.Subject{Kind: t.kind(), ID: id}, nil
}

func newAdminLimitsSetCmd() *cobra.Command {
	var target limitTarget
	cmd := &cobra.Command{
		Use:   "set <key> <value|unlimited>",
		Short: "Set a plan limit, or override it for one org, user or project",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			key := limits.Key(args[0])
			value, err := parseLimitValue(args[1])
			if err != nil {
				return err
			}
			if err := limits.Validate(key, target.kind()); err != nil {
				return err
			}
			a, err := openAdminDB(cmd)
			if err != nil {
				return err
			}
			defer func() { _ = a.conn.Close() }()
			sub, err := a.subject(cmd.Context(), target)
			if err != nil {
				return err
			}
			if sub == nil {
				e := audit.Event{Action: "limit.plan_set", TargetKind: "plan", TargetID: target.plan,
					Detail: map[string]string{"plan": target.plan, "key": string(key), "value": formatLimit(value)}}
				return a.audited(cmd.Context(), e, func(ctx context.Context) error {
					return a.limits.SetPlan(ctx, target.plan, key, value, uuid.Nil)
				})
			}
			e := audit.Event{Action: "limit.override_set", TargetKind: string(sub.Kind), TargetID: sub.ID.String(),
				Detail: map[string]string{"subject_kind": string(sub.Kind), "subject_id": sub.ID.String(), "key": string(key), "value": formatLimit(value)}}
			return a.audited(cmd.Context(), e, func(ctx context.Context) error {
				return a.limits.SetOverride(ctx, *sub, key, value, uuid.Nil)
			})
		},
	}
	target.bind(cmd)
	return cmd
}

func newAdminLimitsUnsetCmd() *cobra.Command {
	var target limitTarget
	cmd := &cobra.Command{
		Use:   "unset <key>",
		Short: "Clear a plan limit or delete an override, reverting to the default",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			key := limits.Key(args[0])
			if err := limits.Validate(key, target.kind()); err != nil {
				return err
			}
			a, err := openAdminDB(cmd)
			if err != nil {
				return err
			}
			defer func() { _ = a.conn.Close() }()
			sub, err := a.subject(cmd.Context(), target)
			if err != nil {
				return err
			}
			if sub == nil {
				e := audit.Event{Action: "limit.plan_cleared", TargetKind: "plan", TargetID: target.plan,
					Detail: map[string]string{"plan": target.plan, "key": string(key)}}
				return a.audited(cmd.Context(), e, func(ctx context.Context) error {
					return a.limits.ClearPlan(ctx, target.plan, key)
				})
			}
			e := audit.Event{Action: "limit.override_deleted", TargetKind: string(sub.Kind), TargetID: sub.ID.String(),
				Detail: map[string]string{"subject_kind": string(sub.Kind), "subject_id": sub.ID.String(), "key": string(key)}}
			return a.audited(cmd.Context(), e, func(ctx context.Context) error {
				return a.limits.DeleteOverride(ctx, *sub, key)
			})
		},
	}
	target.bind(cmd)
	return cmd
}

func newAdminLimitsListCmd() *cobra.Command {
	var plan string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "Print the catalogue defaults, the plan's rows and every override",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := withCfg(cmd)
			if err != nil {
				return err
			}
			a, err := openAdminDB(cmd)
			if err != nil {
				return err
			}
			defer func() { _ = a.conn.Close() }()
			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintln(out, "# defaults ("+string(cfg.Mode)+")")
			for _, d := range limits.Catalogue() {
				_, _ = fmt.Fprintf(out, "%s\t%s\t%s\n", d.Key, d.Subject, formatLimit(modeDefault(d, cfg.Mode)))
			}
			rows, err := a.limits.ListPlan(cmd.Context(), plan)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(out, "# plan "+plan)
			for _, r := range rows {
				_, _ = fmt.Fprintf(out, "%s\t%s\t%s\n", r.Plan, r.Key, formatLimit(r.Value))
			}
			overrides, err := a.limits.ListOverrides(cmd.Context())
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(out, "# overrides")
			for _, o := range overrides {
				_, _ = fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", o.Subject.Kind, o.Subject.ID, o.Key, formatLimit(o.Value))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&plan, "plan", limits.DefaultPlan, "plan whose rows to print")
	return cmd
}

func modeDefault(d limits.Def, mode config.Mode) int64 {
	if mode == config.ModeCloud {
		return d.Cloud
	}
	return d.SelfHosted
}

func parseLimitValue(raw string) (int64, error) {
	if raw == "unlimited" {
		return limits.Unlimited, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0, &InvalidLimitValueError{Value: raw}
	}
	return v, nil
}

func formatLimit(v int64) string {
	if v == limits.Unlimited {
		return "unlimited"
	}
	return strconv.FormatInt(v, 10)
}
