// Command hrisctl is the platform operator CLI. It connects as the schema
// owner (DATABASE_OWNER_URL), not as the application role.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

const usage = `hrisctl is the HRIS platform operator CLI.

Usage:
  hrisctl <command> [subcommand] [flags]

Commands:
  tenant create     Create a tenant, its default roles and the first Super Admin
  holidays import   Load national holidays and cuti bersama from a CSV or JSON file
  user link-employee  Link a user account to an employee record (until user management exists)

Run "hrisctl <command> --help" for the flags of a command.

Environment:
  DATABASE_OWNER_URL                connection string for the schema owner role hris_owner
  FIELD_ENCRYPTION_MASTER_KEY       base64 32-byte master key that wraps tenant data keys
  FIELD_ENCRYPTION_MASTER_KEY_ID    name stored with wrapped keys (default local:v1)
  TENANT_BASE_URL                   web app origin without subdomain (default http://localhost:5173)
  EMAIL_ENABLED                     send the invitation by email (default false: print the link)

Exit codes: 0 success, 1 error, 2 usage error (also an invalid holidays
file, or a tenant, user or employee that user link-employee cannot find),
3 tenant slug already taken.
`

const tenantCreateUsage = `Usage:
  hrisctl tenant create --slug <slug> --name <name> --admin-email <email>

Flags:
`

const tenantUsage = `Usage:
  hrisctl tenant create --slug <slug> --name <name> --admin-email <email>

Subcommands:
  create   Create a tenant, its default roles and the first Super Admin,
           then invite the admin to set a password
`

// Exit codes.
const (
	exitOK        = 0
	exitError     = 1
	exitUsage     = 2
	exitSlugTaken = 3
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// cli carries what every command needs from main.
type cli struct {
	env            platform.LookupFunc
	stdout, stderr io.Writer
	now            func() time.Time
}

// run executes the CLI and returns the process exit code.
func run(ctx context.Context, args []string, env platform.LookupFunc, stdout, stderr io.Writer) int {
	c := cli{env: env, stdout: stdout, stderr: stderr, now: time.Now}
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}

	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return exitOK
	case "tenant":
		return c.runTenant(ctx, args[1:])
	case "holidays":
		return c.runHolidays(ctx, args[1:])
	case "user":
		return c.runUser(ctx, args[1:])
	default:
		fmt.Fprintf(stderr, "hrisctl: unknown command %q\n\n%s", args[0], usage)
		return exitUsage
	}
}

func (c cli) runTenant(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(c.stderr, tenantUsage)
		return exitUsage
	}

	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(c.stdout, tenantUsage)
		return exitOK
	case "create":
		return c.runTenantCreate(ctx, args[1:])
	default:
		fmt.Fprintf(c.stderr, "hrisctl tenant: unknown subcommand %q\n\n%s", args[0], tenantUsage)
		return exitUsage
	}
}

func (c cli) runTenantCreate(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("hrisctl tenant create", flag.ContinueOnError)
	fs.SetOutput(c.stderr)
	slug := fs.String("slug", "", "tenant subdomain, e.g. nusantara for nusantara.<domain>")
	name := fs.String("name", "", `company display name, e.g. "PT Nusantara Teknologi"`)
	adminEmail := fs.String("admin-email", "", "email of the first Super Admin")

	printUsage := func(w io.Writer) {
		fmt.Fprint(w, tenantCreateUsage)
		fs.SetOutput(w)
		fs.PrintDefaults()
		fs.SetOutput(c.stderr)
	}
	// Parse writes its own error line to stderr; usage is printed below so
	// that --help goes to stdout.
	fs.Usage = func() {}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(c.stdout)
			return exitOK
		}
		printUsage(c.stderr)
		return exitUsage
	}

	var missing []string
	for _, f := range []struct{ name, value string }{
		{"--slug", *slug}, {"--name", *name}, {"--admin-email", *adminEmail},
	} {
		if strings.TrimSpace(f.value) == "" {
			missing = append(missing, f.name)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintf(c.stderr, "hrisctl tenant create: missing required flags %s\n", strings.Join(missing, ", "))
		return exitUsage
	}

	cfg, err := loadConfig(c.env)
	if err != nil {
		fmt.Fprintf(c.stderr, "hrisctl tenant create: %v\n", err)
		return exitUsage
	}

	created, err := createTenant(ctx, cfg, tenant.CreateParams{Slug: *slug, Name: *name, AdminEmail: *adminEmail}, c.now())
	switch {
	case errors.Is(err, tenant.ErrSlugTaken):
		fmt.Fprintf(c.stderr, "hrisctl tenant create: slug %q is already taken by another tenant; nothing was changed. Choose another --slug.\n", strings.TrimSpace(*slug))
		return exitSlugTaken
	case errors.Is(err, tenant.ErrInvalidSlug), errors.Is(err, tenant.ErrInvalidInput):
		fmt.Fprintf(c.stderr, "hrisctl tenant create: %v\n", err)
		return exitUsage
	case err != nil:
		fmt.Fprintf(c.stderr, "hrisctl tenant create: %v\n", err)
		return exitError
	}

	t := created.Tenant
	fmt.Fprintf(c.stdout, "Created tenant %s (%s), id %s\n", t.Slug, t.Name, t.ID)
	fmt.Fprintf(c.stdout, "Address: %s\n", tenant.URL(cfg.tenantBaseURL, t.Slug))
	fmt.Fprintf(c.stdout, "Super Admin %s invited, user id %s\n", created.AdminEmail, created.AdminUserID)
	fmt.Fprintf(c.stdout, "Invitation link, valid until %s:\n  %s\n",
		created.InviteExpiresAt.Format(time.RFC3339), tenant.InviteURL(cfg.tenantBaseURL, t.Slug, created.InviteToken))
	if cfg.emailEnabled {
		fmt.Fprintln(c.stdout, "EMAIL_ENABLED is on, but hrisctl cannot send email yet; share the link with the admin yourself.")
	} else {
		fmt.Fprintln(c.stdout, "EMAIL_ENABLED is off, so no email was sent; share the link with the admin yourself.")
	}
	return exitOK
}

type config struct {
	ownerURL      string
	wrapper       fieldcrypt.Wrapper
	tenantBaseURL *url.URL
	emailEnabled  bool
}

// loadConfig reads the environment and reports every problem at once.
func loadConfig(env platform.LookupFunc) (config, error) {
	var cfg config
	var errs []error
	get := func(key string) string {
		v, _ := env(key)
		return strings.TrimSpace(v)
	}

	if cfg.ownerURL = get("DATABASE_OWNER_URL"); cfg.ownerURL == "" {
		errs = append(errs, errors.New("DATABASE_OWNER_URL is required"))
	}

	keyID := get("FIELD_ENCRYPTION_MASTER_KEY_ID")
	if keyID == "" {
		keyID = platform.DefaultFieldEncryptionMasterKeyID
	}
	if raw := get("FIELD_ENCRYPTION_MASTER_KEY"); raw == "" {
		errs = append(errs, errors.New("FIELD_ENCRYPTION_MASTER_KEY is required"))
	} else if key, err := fieldcrypt.ParseMasterKey(raw); err != nil {
		errs = append(errs, fmt.Errorf("FIELD_ENCRYPTION_MASTER_KEY: %w", err))
	} else if cfg.wrapper, err = fieldcrypt.NewLocalWrapper(keyID, key); err != nil {
		errs = append(errs, fmt.Errorf("FIELD_ENCRYPTION_MASTER_KEY: %w", err))
	}

	base := get("TENANT_BASE_URL")
	if base == "" {
		base = platform.DefaultTenantBaseURL
	}
	if u, err := platform.ParseTenantBaseURL(base); err != nil {
		errs = append(errs, err)
	} else {
		cfg.tenantBaseURL = u
	}

	if v := get("EMAIL_ENABLED"); v != "" {
		on, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("EMAIL_ENABLED %q: want true or false", v))
		}
		cfg.emailEnabled = on
	}

	if err := errors.Join(errs...); err != nil {
		return config{}, fmt.Errorf("config: %w", err)
	}
	return cfg, nil
}

func createTenant(ctx context.Context, cfg config, p tenant.CreateParams, now time.Time) (tenant.Created, error) {
	pool, err := platform.NewPool(ctx, cfg.ownerURL)
	if err != nil {
		return tenant.Created{}, err
	}
	defer pool.Close()
	return tenant.Create(ctx, pool, fieldcrypt.NewKeyring(cfg.wrapper), p, now)
}
