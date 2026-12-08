package cmd

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/punchlistdigital/pldi/internal/canonical"
)

func newCanonicalDomainCmd(app *App) *cobra.Command {
	var (
		docRoot, wpRoot, timeoutStr string
		dryRun, verbose, quiet      bool
	)

	cmd := &cobra.Command{
		Use:   "ec2:canonical-domain <instance-id|name> <domain>",
		Short: "Make www or the bare domain the main one and 301-redirect the other",
		Long: `Sets the main domain of a Bitnami WordPress instance. Passing www.example.com
redirects example.com to it; passing example.com redirects www.example.com.

Over SSM it checks that WordPress home/siteurl (wp-config.php and the database)
agree with the main domain, sets AllowOverride All for the docroot in the
WordPress vhosts (restarting Apache only if needed), writes a managed redirect
block at the top of <docroot>/.htaccess (backing up the old file), and checks
the redirect with curl on the instance. A failed check restores .htaccess.`,
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: instanceArgCompletion(app),
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := map[string]string{}
			if cmd.Flags().Changed("wp-root") {
				flags["wp_root"] = wpRoot
			}
			if cmd.Flags().Changed("timeout") {
				flags["timeout"] = timeoutStr
			}
			if err := app.Cfg.ApplyFlags(flags, nil, false); err != nil {
				return err
			}

			settings := app.Cfg.Settings
			timeout := settings.Timeout
			if cmd.Flags().Changed("timeout") {
				d, err := time.ParseDuration(timeoutStr)
				if err != nil {
					return fmt.Errorf("parse --timeout: %w", err)
				}
				timeout = d
			}

			if verbose && quiet {
				return fmt.Errorf("cannot use --verbose and --quiet together")
			}

			return canonical.Run(cmd.Context(), app.EC2, app.SSM, canonical.RunOptions{
				IDOrName: args[0],
				Domain:   args[1],
				DocRoot:  docRoot,
				WPRoot:   settings.WPRoot,
				Timeout:  timeout,
				DryRun:   dryRun,
				Verbose:  verbose,
				Quiet:    quiet,
				Progress: cmd.ErrOrStderr(),
				Stdout:   cmd.OutOrStdout(),
			})
		},
	}

	cmd.Flags().StringVar(&docRoot, "docroot", canonical.DefaultDocRoot, "Apache DocumentRoot holding .htaccess")
	cmd.Flags().StringVar(&wpRoot, "wp-root", "", "directory holding wp-config.php on the instance")
	cmd.Flags().StringVar(&timeoutStr, "timeout", "", "max time for the remote command (e.g. 5m)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the .htaccess block and remote script without sending them")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "stream remote stdout/stderr")
	cmd.Flags().BoolVarP(&quiet, "quiet", "q", false, "suppress progress; errors and summary only")

	return cmd
}
