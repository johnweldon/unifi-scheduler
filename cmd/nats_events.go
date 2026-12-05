package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/johnweldon/unifi-scheduler/pkg/nats"
	"github.com/johnweldon/unifi-scheduler/pkg/output"
	"github.com/johnweldon/unifi-scheduler/pkg/unifi"
	"github.com/johnweldon/unifi-scheduler/pkg/unifi/display"
)

const wanSubsystem = "INTERNET_AND_WAN"

var (
	eventsFollow     bool
	eventsSince      time.Duration
	eventsTypes      []string
	eventsSubsystems []string
	eventsWAN        bool
)

var natsEventsCmd = &cobra.Command{
	Use:     "events",
	Aliases: []string{"event", "evt", "e"},
	Short:   "Replay or follow UniFi events from the NATS event stream",
	Long: `Read UniFi events from the agent's event stream, which keeps the last 1,000
events with one subject per event key.

Without --follow, the command replays the stream (all of it, or the last
--since) and exits once it has caught up. With --follow, it prints new events
as they arrive until interrupted; add --since to replay that much history
first.

--type filters by event key on the server (e.g. CLIENT_CONNECTED_WIRELESS_2);
--subsystem and --wan filter the decoded events. Names are resolved through
the bymac bucket.

Table output is one table when replaying and one line per event when
following. JSON and YAML output hold all replayed events in one document, or
one event per line (JSON) or per document (YAML) when following.`,
	Example: `  # WAN and ISP events in the stream (failed, restored, packet loss, latency)
  unifi-scheduler --nats_url nats://server:4222 nats events --wan

  # The last day of wireless connects
  unifi-scheduler --nats_url nats://server:4222 nats events --since 24h --type CLIENT_CONNECTED_WIRELESS_2

  # Follow new events as JSON lines
  unifi-scheduler --nats_url nats://server:4222 --output json nats events --follow`,
	Args: cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		outputOpts, err := getOutputOptions(cmd)
		cobra.CheckErr(err)

		opts := []nats.ClientOpt{nats.OptNATSUrl(natsURL), nats.OptCreds(natsCreds)}
		s := nats.NewSubscriber(opts...)

		stream := nats.EventStream(baseSubject)

		streamOpts := nats.StreamOpts{Follow: eventsFollow}
		for _, t := range eventsTypes {
			streamOpts.Subjects = append(streamOpts.Subjects, stream+"."+t)
		}

		switch {
		case eventsSince > 0:
			streamOpts.Start = time.Now().Add(-eventsSince)
		case eventsFollow:
			streamOpts.NewOnly = true
		}

		subsystems := map[string]bool{}
		for _, sub := range eventsSubsystems {
			subsystems[sub] = true
		}
		if eventsWAN {
			subsystems[wanSubsystem] = true
		}

		names := macNameResolver(s)
		out := cmd.OutOrStdout()

		var (
			events []unifi.Event
			emit   func(unifi.Event) error
		)

		switch {
		case !eventsFollow:
			emit = func(evt unifi.Event) error {
				events = append(events, evt)
				return nil
			}
		case outputOpts.Format == output.FormatJSON:
			enc := json.NewEncoder(out)
			emit = func(evt unifi.Event) error { return enc.Encode(evt) }
		case outputOpts.Format == output.FormatYAML:
			enc := yaml.NewEncoder(out)
			enc.SetIndent(2)
			defer func() { cobra.CheckErr(enc.Close()) }()
			emit = func(evt unifi.Event) error { return enc.Encode(evt) }
		default:
			emit = func(evt unifi.Event) error {
				_, err := fmt.Fprintln(out, display.EventLine(names, evt))
				return err
			}
		}

		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()

		cobra.CheckErr(s.SubscribeStream(ctx, stream, streamOpts, func(data []byte) error {
			var evt unifi.Event
			if err := json.Unmarshal(data, &evt); err != nil {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: skipping undecodable event: %v\n", err)
				return nil
			}

			if len(subsystems) > 0 && !subsystems[evt.Subsystem] {
				return nil
			}

			return emit(evt)
		}))

		if eventsFollow {
			return
		}

		switch outputOpts.Format {
		case output.FormatTable:
			display.EventLogTable(out, names, events).Render()
		case output.FormatJSON, output.FormatYAML:
			result := map[string]interface{}{
				"events":    events,
				"timestamp": time.Now().Format(time.RFC3339),
				"count":     len(events),
			}
			cobra.CheckErr(outputOpts.CreateFormatter().Write(result))
		}
	},
}

// macNameResolver resolves MACs to their first name in the bymac bucket,
// caching lookups.
func macNameResolver(s *nats.Subscriber) func(unifi.MAC) (string, bool) {
	macBucket := nats.ByMACBucket(baseSubject)
	cache := map[string]string{}

	return func(mac unifi.MAC) (string, bool) {
		k := nats.NormalizeKey(string(mac))

		if v, ok := cache[k]; ok {
			return v, true
		}

		var names []string
		if err := s.Get(macBucket, k, &names); err != nil || len(names) < 1 {
			return string(mac), false
		}

		cache[k] = names[0]

		return names[0], true
	}
}

func init() { // nolint: gochecknoinits
	f := natsEventsCmd.Flags()
	f.BoolVarP(&eventsFollow, "follow", "f", false, "print new events as they arrive until interrupted")
	f.DurationVar(&eventsSince, "since", 0, "replay events from this long ago (e.g. 2h, 24h)")
	f.StringSliceVar(&eventsTypes, "type", nil, "event key to include, e.g. NETWORK_WAN_FAILED_2 (repeatable)")
	f.StringSliceVar(&eventsSubsystems, "subsystem", nil, "subsystem to include, e.g. INTERNET_AND_WAN (repeatable)")
	f.BoolVar(&eventsWAN, "wan", false, "WAN and ISP events only (--subsystem "+wanSubsystem+")")

	natsCmd.AddCommand(natsEventsCmd)
}
