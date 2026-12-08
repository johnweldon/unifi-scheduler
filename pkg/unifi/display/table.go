package display

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"

	"github.com/johnweldon/unifi-scheduler/pkg/unifi"
)

type Renderer interface {
	Render() string
}

// ClientsTable renders clients. The B (blocked) and G (guest) columns are
// hidden unless some client has that flag set.
func ClientsTable(out io.Writer, clients []unifi.Client) Renderer {
	var anyBlocked, anyGuest bool
	for _, c := range clients {
		anyBlocked = anyBlocked || c.IsBlocked
		anyGuest = anyGuest || c.IsGuest
	}

	configs := []table.ColumnConfig{
		{Name: "Name", Align: text.AlignRight, AlignHeader: text.AlignRight, AlignFooter: text.AlignRight, WidthMax: 25},
		{Name: "B", Hidden: !anyBlocked},
		{Name: "G", Hidden: !anyGuest},
		{Name: "W"},
		{Name: "IP"},
		{Name: "Associated"},
		{Name: "Rx", Align: text.AlignRight, AlignHeader: text.AlignRight, AlignFooter: text.AlignRight},
		{Name: "Tx", Align: text.AlignRight, AlignHeader: text.AlignRight, AlignFooter: text.AlignRight},
		{Name: "Rx Rate", Align: text.AlignRight, AlignHeader: text.AlignRight, AlignFooter: text.AlignRight},
		{Name: "Tx Rate", Align: text.AlignRight, AlignHeader: text.AlignRight, AlignFooter: text.AlignRight},
		{Name: "Link"},
	}

	headerRow := table.Row{}
	for _, c := range configs {
		headerRow = append(headerRow, c.Name)
	}

	t := table.NewWriter()
	t.SetStyle(StyleDefault)
	t.SetColumnConfigs(configs)
	t.SetOutputMirror(out)

	t.AppendHeader(headerRow)
	for _, client := range clients {
		t.AppendRow([]interface{}{
			client.DisplayName(),
			string(client.IsBlockedGlyph()),
			string(client.IsGuestGlyph()),
			string(client.IsWiredGlyph()),
			client.DisplayIP(),
			client.DisplayLastAssociated(),
			client.DisplayReceivedBytes(),
			client.DisplaySentBytes(),
			client.DisplayReceiveRate(),
			client.DisplaySendRate(),
			client.DisplaySwitchName(),
		})
	}

	t.AppendFooter(table.Row{
		"", "", "", "", "", "", "", "", "", "",
		fmt.Sprintf("Total %d", t.Length()),
	})

	return t
}

func EventsTable(out io.Writer, displayName func(unifi.MAC) (string, bool), events []unifi.Event) Renderer {
	configs := []table.ColumnConfig{
		{Name: "Name", Align: text.AlignRight, AlignHeader: text.AlignRight, AlignFooter: text.AlignRight},
		{Name: "Event"},
		{Name: "From"},
		{Name: "To"},
		{Name: "When"},
		{Name: "Ago"},
	}

	headerRow := table.Row{}
	for _, c := range configs {
		headerRow = append(headerRow, c.Name)
	}

	t := table.NewWriter()
	t.SetStyle(StyleDefault)
	t.SetColumnConfigs(configs)
	t.SetOutputMirror(out)

	t.AppendHeader(headerRow)

	for _, event := range events {
		name, evt, from, to := eventColumns(displayName, event)

		t.AppendRow([]interface{}{
			name, evt, from, to, event.TimeStamp.ShortTime(), event.TimeStamp.String(),
		})
	}

	t.AppendFooter(table.Row{fmt.Sprintf("Total %d", t.Length())})

	return t
}

// eventColumns returns the name, event, from and to columns for one event.
func eventColumns(displayName func(unifi.MAC) (string, bool), event unifi.Event) (name, evt, from, to string) {
	getName := func(macs ...unifi.MAC) string {
		var names []string
		for _, mac := range macs {
			names = append(names, string(mac))

			if name, ok := displayName(mac); ok {
				return name
			}
		}

		return strings.Join(names, ",")
	}

	evt = string(event.Key)
	to = "-"
	from = "-"

	if strings.HasPrefix(evt, "EVT_") {
		name = getName(event.MAC)
		if len(evt) > 7 {
			evt = evt[7:]
		}
	} else {
		// v2 system-log events (e.g. CLIENT_ROAMED_2) carry resolved
		// names and device names directly instead of role-specific MACs.
		evt = humanizeV2Key(evt)

		name = event.Name
		if name == "" && event.Client != "" {
			if n, ok := displayName(event.Client); ok {
				name = n
			}
		}
		if name == "" {
			name = event.Hostname
		}
		if name == "" {
			name = string(event.Client)
		}
		if name == "" {
			name = event.DeviceName
		}
		if name == "" {
			name = event.Admin
		}

		key := string(event.Key)
		switch {
		case event.DeviceFromName != "" || event.DeviceToName != "":
			if event.DeviceFromName != "" {
				from = event.DeviceFromName
			}
			if event.DeviceToName != "" {
				to = event.DeviceToName
			}
		case strings.Contains(key, "DISCONNECTED") && event.DeviceName != "":
			from = event.DeviceName
		case strings.Contains(key, "CONNECTED") && event.DeviceName != "":
			to = event.DeviceName
		}
	}

	switch event.Key {

	case unifi.EventTypeWirelessUserRoam:

		to = getName(event.AccessPointTo)
		from = getName(event.AccessPointFrom)
		name = getName(event.User)

	case unifi.EventTypeWirelessGuestDisconnected:

		from = getName(event.AccessPoint)
		name = getName(event.Guest)

	case unifi.EventTypeWirelessUserDisconnected:

		from = getName(event.AccessPoint)
		name = getName(event.User)

	case unifi.EventTypeWirelessUserConnected:

		to = getName(event.AccessPoint)
		name = getName(event.User)

	case unifi.EventTypeWirelessUserRoamRadio:

		from = fmt.Sprintf("%s (%d)", event.RadioFrom, event.ChannelFrom)
		to = fmt.Sprintf("%s (%d)", event.RadioTo, event.ChannelTo)
		name = getName(event.User)

	case unifi.EventTypeLANUserConnected:

		to = getName(event.Switch)
		name = getName(event.User)

	case unifi.EventTypeLANUserDisconnected:

		from = getName(event.Switch)
		name = getName(event.User)

	case unifi.EventTypeLANGuestConnected:

		to = getName(event.Switch)
		name = getName(event.Guest)

	case
		unifi.EventTypeLANClientBlocked,
		unifi.EventTypeLANClientUnblocked,
		unifi.EventTypeWirelessClientBlocked,
		unifi.EventTypeWirelessClientUnblocked:

		name = getName(event.Client)

	case
		unifi.EventTypeAccessPointAdopted,
		unifi.EventTypeAccessPointAutoReadopted,
		unifi.EventTypeAccessPointChannelChanged,
		unifi.EventTypeAccessPointConnected,
		unifi.EventTypeAccessPointDeleted,
		unifi.EventTypeAccessPointDetectRogueAP,
		unifi.EventTypeAccessPointIsolated,
		unifi.EventTypeAccessPointIsolated,
		unifi.EventTypeAccessPointLostContact,
		unifi.EventTypeAccessPointPossibleInterference,
		unifi.EventTypeAccessPointRestarted,
		unifi.EventTypeAccessPointRestartedUnknown,
		unifi.EventTypeAccessPointUpgradeFailed,
		unifi.EventTypeAccessPointUpgradeScheduled,
		unifi.EventTypeAccessPointUpgraded:

		name = getName(event.AccessPoint)

	case
		unifi.EventTypeBridgeAutoReadopted,
		unifi.EventTypeBridgeChannelChanged,
		unifi.EventTypeBridgeConnected,
		unifi.EventTypeBridgeLinkRadioChanged,
		unifi.EventTypeBridgeLostContact,
		unifi.EventTypeBridgeRestarted,
		unifi.EventTypeBridgeRestartedUnknown,
		unifi.EventTypeBridgeUpgradeFailed,
		unifi.EventTypeBridgeUpgradeScheduled,
		unifi.EventTypeBridgeUpgraded:

		name = getName(event.Bridge)

	case
		unifi.EventTypeDMConnected,
		unifi.EventTypeDMUpgraded:

		name = getName(event.DM)

	case unifi.EventTypeGatewayWANTransition:

		name = getName(event.Gateway)

	case
		unifi.EventTypeSwitchAutoReadopted,
		unifi.EventTypeSwitchConnected,
		unifi.EventTypeSwitchDetectRogueDHCP,
		unifi.EventTypeSwitchFirmwareCheckFailed,
		unifi.EventTypeSwitchFirmwareDownloadFailed,
		unifi.EventTypeSwitchLostContact,
		unifi.EventTypeSwitchPOEDisconnect,
		unifi.EventTypeSwitchRestarted,
		unifi.EventTypeSwitchRestartedUnknown,
		unifi.EventTypeSwitchSTPPortBlocking,
		unifi.EventTypeSwitchUpgradeFailed,
		unifi.EventTypeSwitchUpgradeScheduled,
		unifi.EventTypeSwitchUpgraded:

		name = getName(event.Switch)

	}

	if name == "" {
		name = string(event.Key)
	}

	return name, evt, from, to
}

// DevicesTable renders devices sorted by name, with each uplink MAC resolved
// to the name of the device it belongs to. A building bridge's far-end unit
// has no device record of its own; its MAC is in the bridge's downlink table
// and resolves to "<bridge> (far end)".
func DevicesTable(out io.Writer, devices []unifi.Device) Renderer {
	configs := []table.ColumnConfig{
		{Name: "Name", Align: text.AlignRight, AlignHeader: text.AlignRight, AlignFooter: text.AlignRight},
		{Name: "Model"},
		{Name: "IP"},
		{Name: "Version"},
		{Name: "State"},
		{Name: "Uptime", Align: text.AlignRight, AlignHeader: text.AlignRight},
		{Name: "Uplink"},
	}

	headerRow := table.Row{}
	for _, c := range configs {
		headerRow = append(headerRow, c.Name)
	}

	t := table.NewWriter()
	t.SetStyle(StyleDefault)
	t.SetColumnConfigs(configs)
	t.SetOutputMirror(out)

	t.AppendHeader(headerRow)

	names := map[unifi.MAC]string{}
	for _, d := range devices {
		names[d.MAC] = d.Name
	}

	for _, d := range devices {
		if d.DeviceType != "ubb" {
			continue
		}

		for _, dl := range d.DownlinkTable {
			if _, ok := names[dl.MAC]; !ok {
				names[dl.MAC] = d.Name + " (far end)"
			}
		}
	}

	sorted := slices.Clone(devices)
	slices.SortStableFunc(sorted, func(a, b unifi.Device) int { return strings.Compare(a.Name, b.Name) })

	for _, d := range sorted {
		uplink := firstNonEmpty(names[d.LastUplink.UplinkMAC], string(d.LastUplink.UplinkMAC), "-")

		t.AppendRow([]interface{}{
			d.Name, d.Model, string(d.IP), d.Version,
			deviceState(d.State), deviceUptime(d), uplink,
		})
	}

	t.AppendFooter(table.Row{"", "", "", "", "", "", fmt.Sprintf("Total %d", t.Length())})

	return t
}

// deviceStates names the UniFi device state codes; others show as "state N".
var deviceStates = map[int64]string{
	0:  "offline",
	1:  "online",
	2:  "pending",
	4:  "upgrading",
	5:  "provisioning",
	6:  "heartbeat missed",
	7:  "adopting",
	9:  "adopt failed",
	11: "isolated",
}

func deviceState(state int64) string {
	if name, ok := deviceStates[state]; ok {
		return name
	}

	return fmt.Sprintf("state %d", state)
}

// deviceUptime gives whole days up for a connected device, and for any
// other how long ago the controller last saw it.
func deviceUptime(d unifi.Device) string {
	if d.State == 1 {
		return fmt.Sprintf("%dd", int64(d.Uptime)/86400)
	}

	if d.LastSeen == 0 {
		return "-"
	}

	return fmt.Sprintf("seen %dd ago", int64(time.Since(d.LastSeen.Time()).Hours())/24)
}

// ClientRecord is a cached client record and whether the client is online.
type ClientRecord struct {
	unifi.Client `yaml:",inline"`

	Online bool `json:"online" yaml:"online"`
}

// ClientRecordsTable renders client records with their online state and
// first and last seen times (UTC).
func ClientRecordsTable(out io.Writer, records []ClientRecord) Renderer {
	configs := []table.ColumnConfig{
		{Name: "Name"},
		{Name: "MAC"},
		{Name: "IP"},
		{Name: "OUI"},
		{Name: "Link"},
		{Name: "Status"},
		{Name: "First Seen"},
		{Name: "Last Seen"},
	}

	headerRow := table.Row{}
	for _, c := range configs {
		headerRow = append(headerRow, c.Name)
	}

	t := table.NewWriter()
	t.SetStyle(StyleDefault)
	t.SetColumnConfigs(configs)
	t.SetOutputMirror(out)

	t.AppendHeader(headerRow)

	seen := func(ts int64) string {
		if ts == 0 {
			return "-"
		}

		return time.Unix(ts, 0).UTC().Format(time.RFC3339)
	}

	for _, r := range records {
		link := "wireless"
		if r.IsWired {
			link = "wired"
		}

		status := "offline"
		if r.Online {
			status = "online"
		}

		t.AppendRow([]interface{}{
			firstNonEmpty(r.Name, r.Hostname, "-"), string(r.MAC), firstNonEmpty(string(r.IP), "-"),
			firstNonEmpty(r.OUI, "-"), link, status, seen(r.FirstSeen), seen(r.LastSeen),
		})
	}

	return t
}

// EventLogTable renders events in the order given with their date, time and
// message, for replaying the event stream.
func EventLogTable(out io.Writer, displayName func(unifi.MAC) (string, bool), events []unifi.Event) Renderer {
	configs := []table.ColumnConfig{
		{Name: "When"},
		{Name: "Name", Align: text.AlignRight, AlignHeader: text.AlignRight, AlignFooter: text.AlignRight},
		{Name: "Event"},
		{Name: "From"},
		{Name: "To"},
		{Name: "Message"},
	}

	headerRow := table.Row{}
	for _, c := range configs {
		headerRow = append(headerRow, c.Name)
	}

	t := table.NewWriter()
	t.SetStyle(StyleDefault)
	t.SetColumnConfigs(configs)
	t.SetOutputMirror(out)

	t.AppendHeader(headerRow)

	for _, event := range events {
		name, evt, from, to := eventColumns(displayName, event)

		t.AppendRow([]interface{}{eventWhen(event), name, evt, from, to, event.Message})
	}

	t.AppendFooter(table.Row{"", fmt.Sprintf("Total %d", t.Length())})

	return t
}

// EventLine renders one event as a line with the EventLogTable columns, for
// following the event stream.
func EventLine(displayName func(unifi.MAC) (string, bool), event unifi.Event) string {
	name, evt, from, to := eventColumns(displayName, event)

	parts := []string{eventWhen(event), fmt.Sprintf("%25s", name), fmt.Sprintf("%-28s", evt)}
	if from != "-" || to != "-" {
		parts = append(parts, from+" -> "+to)
	}
	if event.Message != "" {
		parts = append(parts, event.Message)
	}

	return strings.TrimRight(strings.Join(parts, "  "), " ")
}

func eventWhen(event unifi.Event) string {
	return event.TimeStamp.Time().Format("2006-01-02 15:04:05")
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}

	return ""
}

// v2KeyAcronyms are v2 system-log key tokens kept fully uppercase when
// humanizing keys for display.
var v2KeyAcronyms = map[string]bool{
	"AP": true, "DHCP": true, "DNS": true, "ID": true, "IP": true,
	"ISP": true, "LAN": true, "POE": true, "VPN": true, "WAN": true,
	"WLAN": true,
}

// humanizeV2Key turns a v2 system-log key such as CLIENT_CONNECTED_WIRELESS_2
// into a readable event name like "Connected Wireless".
func humanizeV2Key(key string) string {
	key = strings.TrimSuffix(key, "_2")
	key = strings.TrimPrefix(key, "CLIENT_")

	words := strings.Split(key, "_")
	for i, word := range words {
		if v2KeyAcronyms[word] || word == "" {
			continue
		}

		words[i] = strings.ToUpper(word[:1]) + strings.ToLower(word[1:])
	}

	return strings.Join(words, " ")
}

var StyleDefault = table.Style{
	Name:    "StyleDefault",
	Box:     table.StyleBoxDefault,
	Color:   table.ColorOptionsDefault,
	Format:  table.FormatOptionsDefault,
	HTML:    table.DefaultHTMLOptions,
	Options: table.OptionsNoBordersAndSeparators,
	Title:   table.TitleOptionsBright,
}
