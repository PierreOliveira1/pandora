package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/PierreOliveira1/pandora/internal/guard"
	"github.com/PierreOliveira1/pandora/internal/webui"
)

func newUI(d deps) *cobra.Command {
	var (
		port      int
		noBrowser bool
	)
	cmd := &cobra.Command{
		Use:   "ui",
		Short: "Open the local Pandora UI",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if aiAgentVariable(os.Getenv) != "" {
				return onlyTheUser("the web UI installs skills and changes rules without asking, so only the user can open it: ask the user to run pandora ui in their own terminal")
			}
			var autostart func() (webui.AutostartControl, error)
			if d.autostart != nil {
				autostart = func() (webui.AutostartControl, error) {
					control, err := d.autostart()
					if err != nil {
						return nil, err
					}
					return control, nil
				}
			}
			checker, updates := newUpdateChecker(d)
			var updateAvailable func() (string, bool)
			if updates {
				updateAvailable = checker.Available
			}
			server := webui.New(webui.Options{
				Core:     d.core,
				Registry: d.registry,
				CallLog:  guard.NewLog(d.paths.CallLog()),
				Version:  appVersion(),
				ReloadWebhooks: func(ctx context.Context) {
					d.reloadWebhooks(ctx, false)
				},
				Autostart:       autostart,
				UpdateAvailable: updateAvailable,
			})
			url, done, err := server.Start(cmd.Context(), port)
			if err != nil {
				return err
			}
			if updates {
				go func() {
					_ = checker.Refresh(cmd.Context())
				}()
			}
			fmt.Fprintf(d.stdout, "Pandora UI: %s\n", url)
			fmt.Fprintln(d.stdout, "Press Ctrl+C to stop.")
			if !noBrowser {
				if open := defaultOpenBrowser(); open != nil {
					_ = open(url)
				}
			}
			select {
			case <-cmd.Context().Done():
				return nil
			case err := <-done:
				return err
			}
		},
	}
	cmd.Flags().IntVar(&port, "port", 0, "port to listen on (0 = random)")
	cmd.Flags().BoolVar(&noBrowser, "no-browser", false, "do not open a browser")
	return cmd
}
