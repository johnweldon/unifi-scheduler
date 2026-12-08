package display

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/johnweldon/unifi-scheduler/pkg/unifi"
)

func TestClientsTable(t *testing.T) {
	var buf bytes.Buffer
	clients := []unifi.Client{
		{
			Name:           "TestClient1",
			IP:             unifi.IP("192.168.1.100"),
			MAC:            unifi.MAC("aa:bb:cc:dd:ee:01"),
			IsBlocked:      false,
			IsGuest:        false,
			IsWired:        true,
			BytesReceived:  1024000,
			BytesSent:      2048000,
			AccessPointMAC: "aa:bb:cc:dd:ee:ff",
		},
		{
			Name:           "TestClient2",
			IP:             unifi.IP("192.168.1.101"),
			MAC:            unifi.MAC("aa:bb:cc:dd:ee:02"),
			IsBlocked:      true,
			IsGuest:        true,
			IsWired:        false,
			BytesReceived:  512000,
			BytesSent:      1024000,
			AccessPointMAC: "aa:bb:cc:dd:ee:aa",
		},
	}

	renderer := ClientsTable(&buf, clients)
	if renderer == nil {
		t.Fatal("ClientsTable returned nil renderer")
	}

	output := renderer.Render()
	if output == "" {
		t.Error("ClientsTable rendered empty output")
	}

	// For debugging - let's see what the actual output looks like
	t.Logf("Actual output:\n%s", output)

	// Check that client names appear in output
	if !strings.Contains(output, "TestClient1") {
		t.Error("Output should contain TestClient1")
	}
	if !strings.Contains(output, "TestClient2") {
		t.Error("Output should contain TestClient2")
	}

	// Check that IP addresses appear
	if !strings.Contains(output, "192.168.1.100") {
		t.Error("Output should contain first IP address")
	}
	if !strings.Contains(output, "192.168.1.101") {
		t.Error("Output should contain second IP address")
	}

	// Check that total count appears - check for TOTAL format
	if !strings.Contains(output, "TOTAL 2") {
		t.Error("Output should contain total count")
	}

	// Verify that table headers are present - they are uppercase
	basicHeaders := []string{"NAME", "IP"}
	for _, header := range basicHeaders {
		if !strings.Contains(output, header) {
			t.Errorf("Output should contain header: %s", header)
		}
	}
}

func TestClientsTableFlagColumns(t *testing.T) {
	header := func(clients []unifi.Client) string {
		var buf bytes.Buffer
		return strings.Fields(strings.SplitN(ClientsTable(&buf, clients).Render(), "\n", 2)[0])[1]
	}

	plain := unifi.Client{Name: "plain", IsWired: true}
	if got := header([]unifi.Client{plain}); got != "W" {
		t.Errorf("no blocked or guest client: column after NAME = %q, want W", got)
	}

	if got := header([]unifi.Client{plain, {Name: "blocked", IsBlocked: true}}); got != "B" {
		t.Errorf("a blocked client: column after NAME = %q, want B", got)
	}

	if got := header([]unifi.Client{plain, {Name: "guest", IsGuest: true}}); got != "G" {
		t.Errorf("a guest client: column after NAME = %q, want G", got)
	}
}

func TestEventsTable(t *testing.T) {
	var buf bytes.Buffer

	// Create test events
	events := []unifi.Event{
		{
			Key:         unifi.EventTypeWirelessUserConnected,
			MAC:         unifi.MAC("aa:bb:cc:dd:ee:01"),
			User:        unifi.MAC("aa:bb:cc:dd:ee:01"),
			AccessPoint: unifi.MAC("ap:01:02:03:04:05"),
			TimeStamp:   unifi.TimeStampMilliseconds(time.Now().UnixMilli()),
		},
		{
			Key:         unifi.EventTypeWirelessUserDisconnected,
			MAC:         unifi.MAC("aa:bb:cc:dd:ee:02"),
			User:        unifi.MAC("aa:bb:cc:dd:ee:02"),
			AccessPoint: unifi.MAC("ap:01:02:03:04:06"),
			TimeStamp:   unifi.TimeStampMilliseconds(time.Now().UnixMilli()),
		},
	}

	// Create a display name function
	displayName := func(mac unifi.MAC) (string, bool) {
		switch mac {
		case unifi.MAC("aa:bb:cc:dd:ee:01"):
			return "TestDevice1", true
		case unifi.MAC("aa:bb:cc:dd:ee:02"):
			return "TestDevice2", true
		case unifi.MAC("ap:01:02:03:04:05"):
			return "AccessPoint1", true
		default:
			return "", false
		}
	}

	renderer := EventsTable(&buf, displayName, events)
	if renderer == nil {
		t.Fatal("EventsTable returned nil renderer")
	}

	output := renderer.Render()
	if output == "" {
		t.Error("EventsTable rendered empty output")
	}

	// For debugging
	t.Logf("Events output:\n%s", output)

	// Check that device names appear in output
	if !strings.Contains(output, "TestDevice1") {
		t.Error("Output should contain TestDevice1")
	}
	if !strings.Contains(output, "TestDevice2") {
		t.Error("Output should contain TestDevice2")
	}

	// Check that event types appear (processed event names)
	if !strings.Contains(output, "Connected") {
		t.Error("Output should contain connected event")
	}
	if !strings.Contains(output, "Disconnected") {
		t.Error("Output should contain disconnected event")
	}

	// Check that total count appears - uppercase format
	if !strings.Contains(output, "TOTAL 2") {
		t.Error("Output should contain total count")
	}

	// Verify that table headers are present - uppercase
	expectedHeaders := []string{"NAME", "EVENT"}
	for _, header := range expectedHeaders {
		if !strings.Contains(output, header) {
			t.Errorf("Output should contain header: %s", header)
		}
	}
}

func TestEventsTableWithRoamEvent(t *testing.T) {
	var buf bytes.Buffer

	events := []unifi.Event{
		{
			Key:             unifi.EventTypeWirelessUserRoam,
			User:            unifi.MAC("aa:bb:cc:dd:ee:01"),
			AccessPointFrom: unifi.MAC("ap:01:02:03:04:05"),
			AccessPointTo:   unifi.MAC("ap:01:02:03:04:06"),
			TimeStamp:       unifi.TimeStampMilliseconds(time.Now().UnixMilli()),
		},
	}

	displayName := func(mac unifi.MAC) (string, bool) {
		switch mac {
		case unifi.MAC("aa:bb:cc:dd:ee:01"):
			return "RoamingDevice", true
		case unifi.MAC("ap:01:02:03:04:05"):
			return "OldAP", true
		case unifi.MAC("ap:01:02:03:04:06"):
			return "NewAP", true
		default:
			return "", false
		}
	}

	renderer := EventsTable(&buf, displayName, events)
	output := renderer.Render()

	// Check that roaming event shows correct from/to access points
	if !strings.Contains(output, "RoamingDevice") {
		t.Error("Output should contain roaming device name")
	}
	if !strings.Contains(output, "OldAP") {
		t.Error("Output should contain old access point")
	}
	if !strings.Contains(output, "NewAP") {
		t.Error("Output should contain new access point")
	}
}

func TestEventsTableWithLANEvent(t *testing.T) {
	var buf bytes.Buffer

	events := []unifi.Event{
		{
			Key:       unifi.EventTypeLANUserConnected,
			User:      unifi.MAC("aa:bb:cc:dd:ee:01"),
			Switch:    unifi.MAC("sw:01:02:03:04:05"),
			TimeStamp: unifi.TimeStampMilliseconds(time.Now().UnixMilli()),
		},
	}

	displayName := func(mac unifi.MAC) (string, bool) {
		switch mac {
		case unifi.MAC("aa:bb:cc:dd:ee:01"):
			return "LANDevice", true
		case unifi.MAC("sw:01:02:03:04:05"):
			return "MainSwitch", true
		default:
			return "", false
		}
	}

	renderer := EventsTable(&buf, displayName, events)
	output := renderer.Render()

	// Check that LAN event shows correct device and switch
	if !strings.Contains(output, "LANDevice") {
		t.Error("Output should contain LAN device name")
	}
	if !strings.Contains(output, "MainSwitch") {
		t.Error("Output should contain switch name")
	}
}

func TestEventsTableWithUnknownEvent(t *testing.T) {
	var buf bytes.Buffer

	events := []unifi.Event{
		{
			Key:       "EVT_Unknown_Event",
			MAC:       unifi.MAC("aa:bb:cc:dd:ee:01"),
			TimeStamp: unifi.TimeStampMilliseconds(time.Now().UnixMilli()),
		},
	}

	displayName := func(mac unifi.MAC) (string, bool) {
		return "", false
	}

	renderer := EventsTable(&buf, displayName, events)
	output := renderer.Render()

	// For unknown events, the processed key should be used (removes "EVT_" prefix)
	if !strings.Contains(output, "nown_Event") {
		t.Logf("Unknown event output:\n%s", output)
		t.Error("Output should contain the processed event key")
	}
}

func TestEventsTableWithV2ConnectedEvent(t *testing.T) {
	var buf bytes.Buffer

	events := []unifi.Event{
		{
			Key:        "CLIENT_CONNECTED_WIRELESS_2",
			Client:     unifi.MAC("22:e2:16:26:09:80"),
			Name:       "simeon-chromecast",
			DeviceName: "unifi-ap-casita",
			ESSID:      "weldon",
			TimeStamp:  unifi.TimeStampMilliseconds(time.Now().UnixMilli()),
		},
	}

	displayName := func(mac unifi.MAC) (string, bool) {
		return "", false
	}

	output := EventsTable(&buf, displayName, events).Render()
	t.Logf("V2 connected output:\n%s", output)

	if !strings.Contains(output, "simeon-chromecast") {
		t.Error("Output should contain client name simeon-chromecast")
	}
	if !strings.Contains(output, "unifi-ap-casita") {
		t.Error("Output should contain access point name as TO")
	}
	if strings.Contains(output, "CLIENT_CONNECTED_WIRELESS_2") {
		t.Error("Output should not contain the raw v2 event key")
	}
	if !strings.Contains(output, "Connected Wireless") {
		t.Error("Output should contain readable event name")
	}
}

func TestEventsTableWithV2RoamEvent(t *testing.T) {
	var buf bytes.Buffer

	events := []unifi.Event{
		{
			Key:            "CLIENT_ROAMED_2",
			Client:         unifi.MAC("2e:1a:fb:0e:20:d2"),
			Name:           "john-pixel-9",
			DeviceFromName: "unifi-ap-main-1",
			DeviceToName:   "unifi-ap-indoor",
			TimeStamp:      unifi.TimeStampMilliseconds(time.Now().UnixMilli()),
		},
	}

	displayName := func(mac unifi.MAC) (string, bool) {
		return "", false
	}

	output := EventsTable(&buf, displayName, events).Render()
	t.Logf("V2 roam output:\n%s", output)

	if !strings.Contains(output, "john-pixel-9") {
		t.Error("Output should contain client name john-pixel-9")
	}
	if !strings.Contains(output, "unifi-ap-main-1") {
		t.Error("Output should contain FROM access point")
	}
	if !strings.Contains(output, "unifi-ap-indoor") {
		t.Error("Output should contain TO access point")
	}
	if !strings.Contains(output, "Roamed") {
		t.Error("Output should contain readable event name Roamed")
	}
}

func TestEventsTableWithV2DisconnectedEvent(t *testing.T) {
	var buf bytes.Buffer

	events := []unifi.Event{
		{
			Key:        "CLIENT_DISCONNECTED_WIRED_2",
			Client:     unifi.MAC("bc:24:11:a8:22:1b"),
			Name:       "WIN-NSC8FGN021O 22:1b",
			DeviceName: "unifi-switch-1 Port 3",
			TimeStamp:  unifi.TimeStampMilliseconds(time.Now().UnixMilli()),
		},
	}

	displayName := func(mac unifi.MAC) (string, bool) {
		return "", false
	}

	output := EventsTable(&buf, displayName, events).Render()
	t.Logf("V2 disconnect output:\n%s", output)

	if !strings.Contains(output, "WIN-NSC8FGN021O 22:1b") {
		t.Error("Output should contain client name")
	}
	if !strings.Contains(output, "unifi-switch-1 Port 3") {
		t.Error("Output should contain switch+port as FROM")
	}
}

func TestEventsTableWithV2Event_NameFallsBackToMACLookup(t *testing.T) {
	var buf bytes.Buffer

	events := []unifi.Event{
		{
			Key:       "CLIENT_CONNECTED_WIRELESS_2",
			Client:    unifi.MAC("22:e2:16:26:09:80"),
			TimeStamp: unifi.TimeStampMilliseconds(time.Now().UnixMilli()),
		},
	}

	displayName := func(mac unifi.MAC) (string, bool) {
		if mac == unifi.MAC("22:e2:16:26:09:80") {
			return "LookedUpName", true
		}

		return "", false
	}

	output := EventsTable(&buf, displayName, events).Render()
	t.Logf("V2 MAC fallback output:\n%s", output)

	if !strings.Contains(output, "LookedUpName") {
		t.Error("Output should contain name resolved via MAC lookup")
	}
}

func TestEventsTableWithV2DeviceEvent(t *testing.T) {
	var buf bytes.Buffer

	events := []unifi.Event{
		{
			Key:        "AP_CHANGED_CHANNELS",
			Device:     unifi.MAC("f4:92:bf:59:a8:17"),
			DeviceName: "unifi-ap-mesh-1",
			TimeStamp:  unifi.TimeStampMilliseconds(time.Now().UnixMilli()),
		},
	}

	displayName := func(mac unifi.MAC) (string, bool) {
		return "", false
	}

	output := EventsTable(&buf, displayName, events).Render()
	t.Logf("V2 device event output:\n%s", output)

	if !strings.Contains(output, "unifi-ap-mesh-1") {
		t.Error("Output should contain device name for device-scoped event")
	}
	if !strings.Contains(output, "AP Changed Channels") {
		t.Error("Output should contain readable event name with AP kept uppercase")
	}
}

func TestEventsTableWithV2AdminEvent(t *testing.T) {
	var buf bytes.Buffer

	events := []unifi.Event{
		{
			Key:       "ADMIN_ACCESS",
			Admin:     "John Weldon",
			TimeStamp: unifi.TimeStampMilliseconds(time.Now().UnixMilli()),
		},
	}

	displayName := func(mac unifi.MAC) (string, bool) {
		return "", false
	}

	output := EventsTable(&buf, displayName, events).Render()
	t.Logf("V2 admin event output:\n%s", output)

	if !strings.Contains(output, "John Weldon") {
		t.Error("Output should contain admin name")
	}
	if !strings.Contains(output, "Admin Access") {
		t.Error("Output should contain readable event name")
	}
}

func TestEventsTableWithShortKeyDoesNotPanic(t *testing.T) {
	var buf bytes.Buffer

	events := []unifi.Event{
		{
			Key:       "EVT_X",
			TimeStamp: unifi.TimeStampMilliseconds(time.Now().UnixMilli()),
		},
	}

	displayName := func(mac unifi.MAC) (string, bool) {
		return "", false
	}

	output := EventsTable(&buf, displayName, events).Render()
	if output == "" {
		t.Error("EventsTable should render output for short event keys")
	}
}

func TestStyleDefault(t *testing.T) {
	// Test that StyleDefault is properly configured
	if StyleDefault.Name != "StyleDefault" {
		t.Errorf("StyleDefault.Name = %q, want %q", StyleDefault.Name, "StyleDefault")
	}

	// Verify that style has reasonable settings
	if StyleDefault.Box.Left == "" && StyleDefault.Box.Right == "" {
		// This is expected for NoBordersAndSeparators style
	}
}

func TestEmptyClientsTable(t *testing.T) {
	var buf bytes.Buffer
	var emptyClients []unifi.Client

	renderer := ClientsTable(&buf, emptyClients)
	if renderer == nil {
		t.Fatal("ClientsTable returned nil renderer for empty clients")
	}

	output := renderer.Render()
	if output == "" {
		t.Error("ClientsTable should render headers even for empty input")
	}

	// Should still show total count - uppercase format
	if !strings.Contains(output, "TOTAL 0") {
		t.Error("Output should show total count of 0 for empty table")
	}
}

func TestEmptyEventsTable(t *testing.T) {
	var buf bytes.Buffer
	var emptyEvents []unifi.Event

	displayName := func(mac unifi.MAC) (string, bool) {
		return "", false
	}

	renderer := EventsTable(&buf, displayName, emptyEvents)
	if renderer == nil {
		t.Fatal("EventsTable returned nil renderer for empty events")
	}

	output := renderer.Render()
	if output == "" {
		t.Error("EventsTable should render headers even for empty input")
	}

	// Should still show total count - uppercase format
	if !strings.Contains(output, "TOTAL 0") {
		t.Error("Output should show total count of 0 for empty table")
	}
}

func TestDevicesTable(t *testing.T) {
	var buf bytes.Buffer
	devices := []unifi.Device{
		{
			Name: "switch-b", Model: "USW24", DeviceType: "usw", IP: "10.0.0.3", Version: "7.1",
			MAC: "aa:00:00:00:00:02", State: 1, Uptime: 3 * 86400, LastUplink: unifi.UplinkSummary{UplinkMAC: "aa:00:00:00:00:01"},
		},
		{
			Name: "gateway-a", Model: "UDM", DeviceType: "udm", IP: "10.0.0.1", Version: "4.0",
			MAC: "aa:00:00:00:00:01", State: 1, Uptime: 86400 + 3600,
		},
		{
			Name: "bridge-d", Model: "UBB", DeviceType: "ubb", State: 1, MAC: "aa:00:00:00:00:04",
			DownlinkTable: []unifi.Downlink{{MAC: "aa:00:00:00:00:05"}, {MAC: "aa:00:00:00:00:02"}},
		},
		{
			Name: "switch-e", Model: "US8", DeviceType: "usw", State: 1, MAC: "aa:00:00:00:00:06",
			LastUplink: unifi.UplinkSummary{UplinkMAC: "aa:00:00:00:00:05"},
		},
		{
			Name: "ap-c", Model: "U7", DeviceType: "uap", IP: "10.0.0.4", Version: "6.7",
			MAC: "aa:00:00:00:00:03", LastUplink: unifi.UplinkSummary{UplinkMAC: "bb:00:00:00:00:09"},
			LastSeen: unifi.TimeStamp(time.Now().Add(-110*24*time.Hour - time.Hour).Unix()),
		},
	}

	output := DevicesTable(&buf, devices).Render()
	t.Logf("Actual output:\n%s", output)

	lines := strings.Split(output, "\n")
	if len(lines) < 7 {
		t.Fatalf("expected header, 5 rows and footer, got %d lines", len(lines))
	}

	for i, want := range []string{"ap-c", "bridge-d", "gateway-a", "switch-b", "switch-e"} {
		if !strings.Contains(lines[i+1], want) {
			t.Errorf("row %d should be %s (sorted by name), got %q", i, want, lines[i+1])
		}
	}

	for _, want := range []struct{ row, text string }{
		{lines[4], "3d"},
		{lines[4], "gateway-a"},          // uplink MAC resolved to device name
		{lines[5], "bridge-d (far end)"}, // bridge far-end MAC resolved to the bridge
		{lines[3], "1d"},                 // uptime truncated to whole days
		{lines[3], "-"},                  // no uplink
		{lines[1], "bb:00:00:00:00:09"},  // unknown uplink MAC shown as is
		{lines[1], "offline"},            // state 0 named
		{lines[1], "seen 110d ago"},      // offline: days since last seen, not uptime
		{lines[3], "online"},
	} {
		if !strings.Contains(want.row, want.text) {
			t.Errorf("row %q should contain %q", want.row, want.text)
		}
	}

	if !strings.Contains(output, "TOTAL 5") {
		t.Error("Output should contain total count")
	}
}

func TestClientRecordsTable(t *testing.T) {
	var buf bytes.Buffer
	records := []ClientRecord{
		{
			Client: unifi.Client{
				Hostname: "host-1", MAC: "aa:bb:cc:dd:ee:01", IP: "10.0.0.5", OUI: "Vendor",
				IsWired: true, FirstSeen: 1690596680, LastSeen: 1796489764,
			},
			Online: true,
		},
		{Client: unifi.Client{MAC: "aa:bb:cc:dd:ee:02"}},
	}

	output := ClientRecordsTable(&buf, records).Render()
	t.Logf("Actual output:\n%s", output)

	for _, want := range []string{
		"host-1", "10.0.0.5", "Vendor", "wired", "online", "2023-07-29T02:11:20Z", "2026-12-05T16:56:04Z",
		"aa:bb:cc:dd:ee:02", "wireless", "offline",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("Output should contain %q", want)
		}
	}
}

func TestEventLogTableAndLine(t *testing.T) {
	var buf bytes.Buffer
	ts := time.Date(2026, 12, 5, 3, 16, 19, 0, time.Local)
	evt := unifi.Event{
		Key:        "NETWORK_WAN_FAILED_2",
		DeviceName: "gw",
		Message:    "Internet connection WAN1 is down.",
		Subsystem:  "INTERNET_AND_WAN",
		TimeStamp:  unifi.TimeStampMilliseconds(ts.UnixMilli()),
	}
	noName := func(unifi.MAC) (string, bool) { return "", false }

	output := EventLogTable(&buf, noName, []unifi.Event{evt}).Render()
	t.Logf("Actual output:\n%s", output)

	line := EventLine(noName, evt)
	t.Logf("Line: %s", line)

	for _, want := range []string{"2026-12-05 03:16:19", "gw", "Network WAN Failed", "Internet connection WAN1 is down."} {
		if !strings.Contains(output, want) {
			t.Errorf("table should contain %q", want)
		}
		if !strings.Contains(line, want) {
			t.Errorf("line should contain %q", want)
		}
	}
}
