//go:build !panel

package echod

import (
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/HuskerMinion/techo5/echod/internal/layout"
	"github.com/HuskerMinion/techo5/echod/internal/update"
)

func init() { moreTools = append(moreTools, newUpdateCmd) }

// newUpdateCmd installs the newest release, as the Install button does. It is also how JustAI gets onto a
// device in the first place (install.sh): the new daemon is started from memory for this one command, so the
// whole install, from the signature to the slot on trial, is the updater's own.
func newUpdateCmd() *cobra.Command {
	var check, yes bool
	c := &cobra.Command{
		Use:   "update",
		Short: "Install the newest JustAI release and restart into it",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			found, err := update.Fetch(cmd.Context(), update.Stable)
			if err != nil {
				return err
			}
			fmt.Printf("newest release: %s (this program: %s)\n", found.Version, layout.Version)
			if _, ok := update.OtherSlot(); !ok {
				return errors.New("this device does not start from TECHO5's system slots; install TECHO5's own Linux image on it first")
			}
			if !found.Serves() {
				return fmt.Errorf("%s has nothing for this device", found.Version)
			}
			if check {
				return nil
			}
			if !yes {
				return errors.New("this replaces the system in the other slot and restarts; say so with --yes")
			}
			last, at := -1, time.Time{}
			err = update.Install(cmd.Context(), found, func(done float32) {
				if p := int(done * 100); p != last && (time.Since(at) > 2*time.Second || p == 100) {
					last, at = p, time.Now()
					fmt.Printf("downloading: %d %%\n", p)
				}
			}, func(step string) { fmt.Println(step) })
			return err
		},
	}
	c.Flags().BoolVar(&check, "check", false, "only say what there is")
	c.Flags().BoolVar(&yes, "yes", false, "install it")
	return c
}
