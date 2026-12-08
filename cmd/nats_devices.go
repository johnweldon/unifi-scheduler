package cmd

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/johnweldon/unifi-scheduler/pkg/nats"
	"github.com/johnweldon/unifi-scheduler/pkg/output"
	"github.com/johnweldon/unifi-scheduler/pkg/unifi"
	"github.com/johnweldon/unifi-scheduler/pkg/unifi/display"
)

var natsDevicesCmd = &cobra.Command{
	Use:     "devices",
	Aliases: []string{"device", "dev", "d"},
	Short:   "Display cached UniFi devices from NATS storage",
	Long: `Display the UniFi devices (gateways, switches, access points) cached by a running
'unifi-scheduler nats agent' in the 'devices' key of the details bucket.

The table shows each device's name, model, IP, firmware version, state,
uptime in days (for an offline device, days since it was last seen), and the
device it uplinks to. JSON and YAML output carry the full device records,
including type, port and uplink tables.`,
	Example: `  # Show cached devices
  unifi-scheduler --nats_url nats://server:4222 nats devices

  # Full device records as JSON
  unifi-scheduler --nats_url nats://server:4222 --output json nats devices`,
	Run: func(cmd *cobra.Command, args []string) {
		opts := []nats.ClientOpt{nats.OptNATSUrl(natsURL), nats.OptCreds(natsCreds)}
		s := nats.NewSubscriber(opts...)

		var into []unifi.Device
		cobra.CheckErr(s.Get(nats.DetailBucket(baseSubject), nats.DevicesKey, &into))

		outputOpts, err := getOutputOptions(cmd)
		cobra.CheckErr(err)

		switch outputOpts.Format {
		case output.FormatTable:
			display.DevicesTable(cmd.OutOrStdout(), into).Render()
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%70s\n", time.Now().Format(time.RFC1123))
		case output.FormatJSON, output.FormatYAML:
			result := map[string]interface{}{
				"devices":   into,
				"timestamp": time.Now().Format(time.RFC3339),
				"count":     len(into),
			}
			cobra.CheckErr(outputOpts.CreateFormatter().Write(result))
		}
	},
}

func init() { // nolint: gochecknoinits
	natsCmd.AddCommand(natsDevicesCmd)
}
