package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Mickyj70/sky/internal/provider"
	"github.com/spf13/cobra"
)

func providersCommand(asJSON *bool, router *provider.Router) *cobra.Command {
	return &cobra.Command{
		Use: "providers", Short: "Show bundled observation providers and capabilities", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			status := router.Status()
			if *asJSON {
				if err := json.NewEncoder(out).Encode(status); err != nil {
					return &executionError{err}
				}
				return nil
			}
			for _, adapter := range status {
				queries := make([]string, 0, len(adapter.Queries))
				for _, query := range adapter.Queries {
					queries = append(queries, string(query))
				}
				if _, err := fmt.Fprintf(out, "%s · %s\n  Queries: %s\n  Data: %s\n",
					terminalText(adapter.Name), terminalText(adapter.License), strings.Join(queries, ", "), terminalText(adapter.DataURL)); err != nil {
					return &executionError{err}
				}
			}
			return nil
		},
	}
}
