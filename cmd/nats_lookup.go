package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/johnweldon/unifi-scheduler/pkg/nats"
	"github.com/johnweldon/unifi-scheduler/pkg/output"
	"github.com/johnweldon/unifi-scheduler/pkg/unifi"
	"github.com/johnweldon/unifi-scheduler/pkg/unifi/display"
)

var natsLookupCmd = &cobra.Command{
	Use:     "lookup <name|ip|mac>...",
	Aliases: []string{"lu", "l"},
	Short:   "Look up cached client records by name, IP or MAC",
	Long: `Resolve each argument through the byname bucket (names, hostnames, IPv4 and
IPv6 addresses and MACs, normalized as the agent stores them) and show the
cached record for every MAC it maps to.

Per-MAC records come from the controller's all-clients list, whose last seen
time lags; when a MAC is in the active clients snapshot, the active record is
merged over it and the client is shown as online.

An argument with no byname entry is reported on stderr with its normalized
key, and the command exits non-zero after showing the others.`,
	Example: `  # Look up by name, IP and MAC
  unifi-scheduler --nats_url nats://server:4222 nats lookup rpi4-1 10.0.0.5 B0:E5:EF:02:74:D0

  # Full records as JSON
  unifi-scheduler --nats_url nats://server:4222 --output json nats lookup rpi4-1`,
	Args: cobra.MinimumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		opts := []nats.ClientOpt{nats.OptNATSUrl(natsURL), nats.OptCreds(natsCreds)}
		s := nats.NewSubscriber(opts...)

		outputOpts, err := getOutputOptions(cmd)
		cobra.CheckErr(err)

		detailBucket := nats.DetailBucket(baseSubject)

		// Raw active records, so merging one over a per-MAC record changes
		// only the fields the active record carries.
		var active []json.RawMessage
		if err := s.Get(detailBucket, nats.ActiveKey, &active); err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "warning: active clients unavailable, online state unknown: %v\n", err)
		}

		activeByMAC := map[unifi.MAC]json.RawMessage{}
		for _, raw := range active {
			var c struct {
				MAC unifi.MAC `json:"mac"`
			}
			if json.Unmarshal(raw, &c) == nil {
				activeByMAC[c.MAC] = raw
			}
		}

		var (
			records []display.ClientRecord
			missing int
		)

		for _, arg := range args {
			key := nats.NormalizeKey(arg)

			var macs []string
			if err := s.Get(nats.ByNameBucket(baseSubject), key, &macs); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "no entry for %q (key %q) in %s\n", arg, key, nats.ByNameBucket(baseSubject))
				missing++

				continue
			}

			for _, mac := range macs {
				rec := display.ClientRecord{Client: unifi.Client{MAC: unifi.MAC(mac)}}
				_ = s.Get(detailBucket, nats.NormalizeKey(mac), &rec.Client)

				if raw, ok := activeByMAC[rec.MAC]; ok {
					cobra.CheckErr(json.Unmarshal(raw, &rec.Client))
					rec.Online = true
				}

				records = append(records, rec)
			}
		}

		switch outputOpts.Format {
		case output.FormatTable:
			if len(records) > 0 {
				display.ClientRecordsTable(cmd.OutOrStdout(), records).Render()
			}
		case output.FormatJSON, output.FormatYAML:
			result := map[string]interface{}{
				"clients":   records,
				"timestamp": time.Now().Format(time.RFC3339),
				"count":     len(records),
			}
			cobra.CheckErr(outputOpts.CreateFormatter().Write(result))
		}

		if missing > 0 {
			os.Exit(1)
		}
	},
}

func init() { // nolint: gochecknoinits
	natsCmd.AddCommand(natsLookupCmd)
}
