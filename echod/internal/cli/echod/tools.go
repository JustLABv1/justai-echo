package echod

import "github.com/spf13/cobra"

// moreTools are the commands not every build has.
var moreTools []func() *cobra.Command

func newToolsCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "tools",
		Short: "Hardware diagnostics run on the device",
		Long: "Direct access to the Echo Dot's audio and LED hardware, for characterising it\n" +
			"and for checking a unit after install.",
	}
	c.AddCommand(newMicCmd(), newLEDCmd(), newClockCmd(), newInfoCmd(), newButtonsCmd(), newI2CCmd(), newMuteCmd(),
		newMixerCmd(), newPlayCmd(), newWakeCmd(), newVoiceCmd(), newMediaCmd(), newEchoCmd(),
		newRemountCmd(), newKernelCmd(), newVendorWakeCmd(), newVendorWakeAdoptCmd(), newVendorWakeTestCmd(), newSecurityCheckCmd())
	for _, f := range moreTools {
		c.AddCommand(f())
	}
	return c
}
