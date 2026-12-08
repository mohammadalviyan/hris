package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
)

const userUsage = `Usage:
  hrisctl user link-employee --slug <slug> --email <user email> [--employee-email <email> | --employee-number <number>]

Subcommands:
  link-employee   Link a user account to an employee record, so the user
                  gets the "Saya" menu (clock-in, face enrollment, leave)
`

const userLinkUsage = `Usage:
  hrisctl user link-employee --slug <slug> --email <user email> [--employee-email <email> | --employee-number <number>]

Sets users.employee_id until the user management screen exists. The
employee is found by --employee-number, by --employee-email, or by default
by the user's own email. An employee can be linked to one user only.
Linking again to the same employee changes nothing. Recorded in the audit
log (user.link_employee).

Development: create an employee in the app with the Super Admin's email
(e.g. admin@nusantara.test), then
  hrisctl user link-employee --slug nusantara --email admin@nusantara.test

Flags:
`

// Errors of linkEmployee, reported as usage errors (exit 2).
var (
	errTenantNotFound   = errors.New("tenant not found")
	errUserNotFound     = errors.New("user not found")
	errEmployeeNotFound = errors.New("employee not found")
	errEmployeeTaken    = errors.New("employee is already linked to another user")
)

func (c cli) runUser(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(c.stderr, userUsage)
		return exitUsage
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(c.stdout, userUsage)
		return exitOK
	case "link-employee":
		return c.runUserLink(ctx, args[1:])
	default:
		fmt.Fprintf(c.stderr, "hrisctl user: unknown subcommand %q\n\n%s", args[0], userUsage)
		return exitUsage
	}
}

func (c cli) runUserLink(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("hrisctl user link-employee", flag.ContinueOnError)
	fs.SetOutput(c.stderr)
	slug := fs.String("slug", "", "tenant subdomain, e.g. nusantara")
	email := fs.String("email", "", "email of the user account")
	empEmail := fs.String("employee-email", "", "email of the employee (default: --email)")
	empNumber := fs.String("employee-number", "", "employee number (instead of --employee-email)")
	printUsage := func(w io.Writer) {
		fmt.Fprint(w, userLinkUsage)
		fs.SetOutput(w)
		fs.PrintDefaults()
		fs.SetOutput(c.stderr)
	}
	fs.Usage = func() {}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(c.stdout)
			return exitOK
		}
		printUsage(c.stderr)
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(c.stderr, "hrisctl user link-employee: unexpected arguments %s\n", strings.Join(fs.Args(), " "))
		return exitUsage
	}
	var missing []string
	for _, f := range []struct{ name, value string }{{"--slug", *slug}, {"--email", *email}} {
		if strings.TrimSpace(f.value) == "" {
			missing = append(missing, f.name)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintf(c.stderr, "hrisctl user link-employee: missing required flags %s\n", strings.Join(missing, ", "))
		return exitUsage
	}
	if strings.TrimSpace(*empEmail) != "" && strings.TrimSpace(*empNumber) != "" {
		fmt.Fprintln(c.stderr, "hrisctl user link-employee: pass --employee-email or --employee-number, not both")
		return exitUsage
	}
	ownerURL, _ := c.env("DATABASE_OWNER_URL")
	if ownerURL = strings.TrimSpace(ownerURL); ownerURL == "" {
		fmt.Fprintln(c.stderr, "hrisctl user link-employee: config: DATABASE_OWNER_URL is required")
		return exitUsage
	}
	pool, err := platform.NewPool(ctx, ownerURL)
	if err != nil {
		fmt.Fprintf(c.stderr, "hrisctl user link-employee: %v\n", err)
		return exitError
	}
	defer pool.Close()

	p := linkParams{
		slug: strings.TrimSpace(*slug), email: strings.ToLower(strings.TrimSpace(*email)),
		employeeEmail: strings.ToLower(strings.TrimSpace(*empEmail)), employeeNumber: strings.TrimSpace(*empNumber),
	}
	if p.employeeEmail == "" && p.employeeNumber == "" {
		p.employeeEmail = p.email
	}
	res, err := linkEmployee(ctx, pool, p)
	switch {
	case errors.Is(err, errTenantNotFound), errors.Is(err, errUserNotFound), errors.Is(err, errEmployeeNotFound), errors.Is(err, errEmployeeTaken):
		fmt.Fprintf(c.stderr, "hrisctl user link-employee: %v; nothing was changed\n", err)
		return exitUsage
	case err != nil:
		fmt.Fprintf(c.stderr, "hrisctl user link-employee: %v\n", err)
		return exitError
	}
	if res.unchanged {
		fmt.Fprintf(c.stdout, "User %s is already linked to employee %s (%s); nothing to do\n", p.email, res.employeeNumber, res.employeeName)
	} else {
		fmt.Fprintf(c.stdout, "Linked user %s to employee %s (%s)\n", p.email, res.employeeNumber, res.employeeName)
		fmt.Fprintln(c.stdout, "Sign in again (or reload) to see the Saya menu.")
	}
	return exitOK
}

type linkParams struct {
	slug, email, employeeEmail, employeeNumber string
}

type linkResult struct {
	employeeNumber, employeeName string
	unchanged                    bool
}

// linkEmployee sets users.employee_id in the tenant's session as the
// owner role and writes the audit entry in the same transaction. The owner
// role is not bound by Row Level Security (superuser in dev), so every
// query filters by tenant_id itself.
func linkEmployee(ctx context.Context, pool platform.TxBeginner, p linkParams) (linkResult, error) {
	var res linkResult
	var tenantID uuid.UUID
	err := platform.InTx(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT id FROM tenants WHERE slug = $1", p.slug).Scan(&tenantID)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return res, fmt.Errorf("%w: %q", errTenantNotFound, p.slug)
	}
	if err != nil {
		return res, err
	}
	s := platform.TenantSession{TenantID: tenantID}
	err = platform.InTenantTx(ctx, pool, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var userID uuid.UUID
		var current *uuid.UUID
		err := tx.QueryRow(ctx, "SELECT id, employee_id FROM users WHERE tenant_id = $1 AND lower(email) = lower($2) FOR UPDATE", tenantID, p.email).Scan(&userID, &current)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %q", errUserNotFound, p.email)
		}
		if err != nil {
			return err
		}
		var empID uuid.UUID
		if p.employeeNumber != "" {
			err = tx.QueryRow(ctx, "SELECT id, employee_number, full_name FROM employees WHERE tenant_id = $1 AND employee_number = $2", tenantID, p.employeeNumber).
				Scan(&empID, &res.employeeNumber, &res.employeeName)
		} else {
			err = tx.QueryRow(ctx, "SELECT id, employee_number, full_name FROM employees WHERE tenant_id = $1 AND lower(email) = lower($2)", tenantID, p.employeeEmail).
				Scan(&empID, &res.employeeNumber, &res.employeeName)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %s%s", errEmployeeNotFound, p.employeeNumber, p.employeeEmail)
		}
		if err != nil {
			return err
		}
		if current != nil && *current == empID {
			res.unchanged = true
			return nil
		}
		var other bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM users WHERE tenant_id = $1 AND employee_id = $2 AND id <> $3)", tenantID, empID, userID).Scan(&other); err != nil {
			return err
		}
		if other {
			return errEmployeeTaken
		}
		if _, err := tx.Exec(ctx, "UPDATE users SET employee_id = $1 WHERE tenant_id = $2 AND id = $3", empID, tenantID, userID); err != nil {
			return err
		}
		_, err = audit.Write(ctx, tx, s, audit.Entry{
			Action: "user.link_employee", EntityType: "user", EntityID: userID, EmployeeID: empID,
			Before: map[string]any{"employee_id": current}, After: map[string]any{"employee_id": empID},
		})
		return err
	})
	return res, err
}
