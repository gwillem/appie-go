package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	appie "github.com/gwillem/appie-go"
	"github.com/jessevdk/go-flags"
)

// version is set at build time via -ldflags "-X main.version=..."
var version = "dev"

var globalOpts struct {
	Config  string `short:"c" long:"config" description:"Path to config file"`
	Verbose bool   `short:"v" long:"verbose" description:"Verbose output"`
	Site    string `long:"site" env:"APPIE_SITE" choice:"nl" choice:"be" description:"Albert Heijn site (default: saved at login, else nl)"`

	Login    loginCommand        `command:"login" description:"Login to Albert Heijn"`
	Product  productCommand      `command:"product" description:"Search for products"`
	Receipt  receiptCommand      `command:"receipt" description:"Show, download and delete receipts"`
	Order    orderCommand        `command:"order" description:"Show and change orders"`
	Shoplist shoppingListCommand `command:"shoplist" description:"Show and change shopping lists"`
	Koopje   koopjeCommand       `command:"koopje" description:"Show last-chance bargains at a store"`
	Update   updateCommand       `command:"update" description:"Update appie to the latest version"`
}

func clientOpts() []appie.Option {
	opts := []appie.Option{appie.WithConfigPath(globalOpts.Config)}
	if globalOpts.Site != "" {
		opts = append(opts, appie.WithSite(globalOpts.Site))
	}
	if globalOpts.Verbose {
		opts = append(opts, appie.WithLogger(log.New(os.Stderr, "", log.Ltime)))
	}
	return opts
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one command line and returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if globalOpts.Config == "" {
		globalOpts.Config = appie.DefaultConfigPath()
	}

	// Without flags.PrintErrors, because some errors are replaced below.
	p := flags.NewNamedParser("appie", flags.HelpFlag|flags.PassDoubleDash)
	if _, err := p.AddGroup("Application Options", "", &globalOpts); err != nil {
		fmt.Fprintln(stderr, err) //nolint:errcheck
		return 1
	}
	p.CommandHandler = func(c flags.Commander, args []string) error {
		if len(args) > 0 {
			return fmt.Errorf("unexpected argument %q", args[0])
		}
		if c == nil {
			return nil
		}
		return c.Execute(args)
	}

	rest, err := p.ParseArgs(args)
	if err == nil {
		return 0
	}
	if flags.WroteHelp(err) {
		fmt.Fprintln(stdout, err) //nolint:errcheck
		return 0
	}
	if ferr, ok := errors.AsType[*flags.Error](err); ok {
		switch ferr.Type {
		case flags.ErrCommandRequired:
			p.WriteHelp(stdout)
			return 0
		case flags.ErrUnknownCommand:
			// Every ID has a digit, no command has one.
			if p.Active != nil && p.Active.Find("show") != nil && len(rest) > 0 && strings.ContainsAny(rest[0], "0123456789") {
				err = fmt.Errorf("unknown command %q, did you mean: appie %s show %s", rest[0], p.Active.Name, rest[0])
			}
		}
	}
	fmt.Fprintln(stderr, err) //nolint:errcheck
	code := exitCode(err)
	if code == 4 {
		fmt.Fprintln(stderr, "Log in with: appie login") //nolint:errcheck
	}
	return code
}

// exitCode returns 3 if something was not found, 4 if the user is not logged in,
// and 1 for other errors.
func exitCode(err error) int {
	switch {
	case errors.Is(err, appie.ErrNotAuthenticated):
		return 4
	case errors.Is(err, appie.ErrNotFound):
		return 3
	}
	return 1
}

func init() {
	for _, arg := range os.Args[1:] {
		if arg == "--version" || arg == "-V" {
			fmt.Println("appie", version)
			os.Exit(0)
		}
	}
}
