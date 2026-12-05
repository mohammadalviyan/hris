// Command hrisctl is the platform operator CLI. It connects as the schema
// owner (DATABASE_OWNER_URL), not as the application role.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const usage = `hrisctl is the HRIS platform operator CLI.

Usage:
  hrisctl <command> [subcommand] [flags]

Commands:
  tenant create   Create a tenant, its default roles and the first Super Admin

Run "hrisctl <command> --help" for the flags of a command.

Environment:
  DATABASE_OWNER_URL   connection string for the schema owner role hris_owner
`

const tenantCreateUsage = `Usage:
  hrisctl tenant create --slug <slug> --name <name> --admin-email <email>

Flags:
`

const tenantUsage = `Usage:
  hrisctl tenant create --slug <slug> --name <name> --admin-email <email>

Subcommands:
  create   Create a tenant, its default roles and the first Super Admin,
           then email the admin an invitation to set a password
`

// errNotImplemented marks commands whose implementation lands in a later task.
var errNotImplemented = errors.New("not implemented yet (HRIS-003)")

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the CLI and returns the process exit code: 0 on success,
// 1 when the command fails, 2 on a usage error.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}

	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	case "tenant":
		return runTenant(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "hrisctl: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

func runTenant(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, tenantUsage)
		return 2
	}

	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, tenantUsage)
		return 0
	case "create":
		return runTenantCreate(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "hrisctl tenant: unknown subcommand %q\n\n%s", args[0], tenantUsage)
		return 2
	}
}

func runTenantCreate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("hrisctl tenant create", flag.ContinueOnError)
	fs.SetOutput(stderr)
	slug := fs.String("slug", "", "tenant subdomain, e.g. nusantara for nusantara.<domain>")
	name := fs.String("name", "", `company display name, e.g. "PT Nusantara Teknologi"`)
	adminEmail := fs.String("admin-email", "", "email of the first Super Admin")

	printUsage := func(w io.Writer) {
		fmt.Fprint(w, tenantCreateUsage)
		fs.SetOutput(w)
		fs.PrintDefaults()
		fs.SetOutput(stderr)
	}
	// Parse writes its own error line to stderr; usage is printed below so
	// that --help goes to stdout.
	fs.Usage = func() {}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(stdout)
			return 0
		}
		printUsage(stderr)
		return 2
	}

	var missing []string
	for _, f := range []struct{ name, value string }{
		{"--slug", *slug}, {"--name", *name}, {"--admin-email", *adminEmail},
	} {
		if f.value == "" {
			missing = append(missing, f.name)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintf(stderr, "hrisctl tenant create: missing required flags %s\n", strings.Join(missing, ", "))
		return 2
	}

	fmt.Fprintf(stderr, "hrisctl tenant create: %v\n", errNotImplemented)
	return 1
}
