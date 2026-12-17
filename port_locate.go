package main

import (
	"cmp"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"time"
)

type PortLocateCommand struct {
	Address  string   `required:"" help:"the Netgear switch's IP address or host name to connect to" short:"a"`
	Targets  []string `arg:"" name:"target" help:"IP address or host name of a device to locate (IPv4)"`
	Count    int      `optional:"" default:"1000" help:"UDP datagrams per burst"`
	Size     int      `optional:"" default:"1400" help:"payload bytes per datagram (1-1472, so a datagram fits one Ethernet frame)"`
	Bytes    int      `optional:"" help:"burst size in payload bytes; sets --count to send that many bytes in datagrams of --size"`
	Repeat   int      `optional:"" default:"1" help:"measure this many times per target and use the median, which evens out other traffic"`
	MinRatio float64  `optional:"" default:"0.8" help:"report a port only if its Bytes Sent grew by at least this share of the burst"`
	MaxBytes int64    `optional:"" default:"5000000" help:"refuse to send more than this many bytes (on the wire) per target, over all repeats"`
	Rate     int      `optional:"" default:"5" help:"send at most this many Mbit/s, so the burst doesn't flood a port or a slow link (Wi-Fi, VPN) on the way"`
	UdpPort  int      `optional:"" name:"udp-port" default:"9" help:"UDP port to send to; 9 (discard) is usually closed"`
	DryRun   bool     `optional:"" help:"show what would be sent and read the counters once, without sending anything"`
}

// ethernetOverhead is what a UDP payload gains on its way through an Ethernet port: the UDP (8), IPv4 (20) and
// Ethernet (14) headers and the frame check sequence (4). The switches count these bytes too.
const ethernetOverhead = 8 + 20 + 14 + 4

// minEthernetFrame is the smallest frame on the wire; shorter ones are padded
const minEthernetFrame = 64

// maxUdpPayload is the largest UDP payload that fits a standard 1500-byte Ethernet frame without fragments
const maxUdpPayload = 1472

// sendBurst, counterSettleDelay and tunnelInterface are variables so tests can replace the network, skip the wait
// and choose the route
var (
	sendBurst          = sendUdpBurst
	counterSettleDelay = 500 * time.Millisecond
	tunnelInterface    = tunnelInterfaceTo
)

// portDelta is how much a port's counters grew between two reads
type portDelta struct {
	Port     int
	Sent     int64
	Received int64
}

// portMatch is the outcome of one target: the port it is on (0 when unsure) and the evidence
type portMatch struct {
	Target      string
	Address     string
	Port        int
	BurstBytes  int64
	Best        portDelta
	Ratio       float64
	Second      *portDelta
	SecondRatio float64
	Uplink      *portDelta
	UplinkRatio float64
}

var errCounterWentBack = errors.New("a port counter went back between two reads (reset or wrapped)")

func (cmd *PortLocateCommand) Run(args *GlobalOptions) error {
	if err := cmd.validate(); err != nil {
		return err
	}
	err := ensureModelIsGs30xEPOrGs105pe(args, cmd.Address)
	if err != nil {
		return err
	}
	addresses := make([]*net.UDPAddr, len(cmd.Targets))
	for i, target := range cmd.Targets {
		if addresses[i], err = resolveTarget(target, cmd.UdpPort); err != nil {
			return err
		}
		if tunnel := tunnelInterface(addresses[i]); tunnel != "" && !args.Quiet {
			fmt.Fprintf(os.Stderr, "%s is reached through %s, a VPN or other tunnel. The switch then counts the tunnel's "+
				"packets, not a burst to %s, so the result can name the same port for every device. Run port locate on a "+
				"computer connected to the switch's network.\n", target, tunnel, target)
		}
	}
	burstBytes := int64(cmd.Count) * wireBytes(cmd.Size)

	if cmd.DryRun {
		statistics, err := requestPortStatistics(args, cmd.Address)
		if err != nil {
			return err
		}
		if !args.Quiet {
			fmt.Fprintf(os.Stderr, "read the counters of %d ports; dry run, nothing sent\n", len(statistics))
		}
		header := []string{"Target", "Address", "Datagrams", "Datagram Size", "Burst Bytes", "Repeat"}
		var content [][]string
		for i, target := range cmd.Targets {
			content = append(content, []string{target, addresses[i].IP.String(), strconv.Itoa(cmd.Count),
				strconv.Itoa(cmd.Size), strconv.FormatInt(burstBytes, 10), strconv.Itoa(cmd.Repeat)})
		}
		printTable(args.OutputFormat, "port_locate_dry_run", header, content)
		return nil
	}

	var matches []portMatch
	for i, target := range cmd.Targets {
		match, err := cmd.locate(args, target, addresses[i])
		if err != nil {
			return fmt.Errorf("locating %s: %w", target, err)
		}
		matches = append(matches, match)
		if match.Port == 0 && match.UplinkRatio < cmd.MinRatio && !args.Quiet {
			fmt.Fprintf(os.Stderr, "%s: no port received %.2f of the burst, the uplink included, so datagrams were lost before "+
				"reaching the switch; try a lower --rate, or check that %s is reached through this switch\n",
				target, cmd.MinRatio, target)
		}
	}
	header, content := portLocateTable(matches)
	printTable(args.OutputFormat, "port_locate", header, content)
	return nil
}

func (cmd *PortLocateCommand) validate() error {
	if cmd.Size < 1 || cmd.Size > maxUdpPayload {
		return fmt.Errorf("--size must be between 1 and %d, not %d", maxUdpPayload, cmd.Size)
	}
	if cmd.Bytes < 0 {
		return fmt.Errorf("--bytes must not be negative, not %d", cmd.Bytes)
	}
	if cmd.Bytes > 0 {
		cmd.Count = (cmd.Bytes + cmd.Size - 1) / cmd.Size
	}
	if cmd.Count < 1 {
		return fmt.Errorf("--count must be at least 1, not %d", cmd.Count)
	}
	if cmd.Repeat < 1 {
		return fmt.Errorf("--repeat must be at least 1, not %d", cmd.Repeat)
	}
	if cmd.MinRatio <= 0 {
		return fmt.Errorf("--min-ratio must be above 0, not %g", cmd.MinRatio)
	}
	if cmd.Rate < 1 {
		return fmt.Errorf("--rate must be at least 1 Mbit/s, not %d", cmd.Rate)
	}
	if cmd.UdpPort < 1 || cmd.UdpPort > 65535 {
		return fmt.Errorf("--udp-port must be between 1 and 65535, not %d", cmd.UdpPort)
	}
	total := int64(cmd.Repeat) * int64(cmd.Count) * wireBytes(cmd.Size)
	if total > cmd.MaxBytes {
		return fmt.Errorf("would send %d bytes per target (%d x %d datagrams of %d bytes on the wire), more than --max-bytes %d; lower --count or --repeat, or raise --max-bytes",
			total, cmd.Repeat, cmd.Count, wireBytes(cmd.Size), cmd.MaxBytes)
	}
	return nil
}

// wireBytes is how many bytes a datagram with this payload takes on an Ethernet port
func wireBytes(payload int) int64 {
	return int64(max(payload+ethernetOverhead, minEthernetFrame))
}

func resolveTarget(target string, port int) (*net.UDPAddr, error) {
	address, err := net.ResolveUDPAddr("udp4", net.JoinHostPort(target, strconv.Itoa(port)))
	if err != nil {
		return nil, fmt.Errorf("can't resolve target %s to an IPv4 address: %w", target, err)
	}
	return address, nil
}

// tunnelInterfaceTo returns the name of the network interface the computer would send to address through, if it is
// a point-to-point interface such as a VPN tunnel, and "" otherwise. Dialing UDP sends nothing.
func tunnelInterfaceTo(address *net.UDPAddr) string {
	conn, err := net.DialUDP("udp4", nil, address)
	if err != nil {
		return ""
	}
	local := conn.LocalAddr().(*net.UDPAddr).IP
	_ = conn.Close()
	interfaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range interfaces {
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, interfaceAddress := range addresses {
			if network, ok := interfaceAddress.(*net.IPNet); ok && network.IP.Equal(local) {
				if iface.Flags&net.FlagPointToPoint != 0 {
					return iface.Name
				}
				return ""
			}
		}
	}
	return ""
}

// locate measures cmd.Repeat times, each time reading the counters, sending a burst and reading them again.
// A sample whose counters went back is measured once more.
func (cmd *PortLocateCommand) locate(args *GlobalOptions, target string, address *net.UDPAddr) (portMatch, error) {
	var samples [][]portDelta
	var bursts []int64
	before, err := requestPortStatistics(args, cmd.Address)
	if err != nil {
		return portMatch{}, err
	}
	for len(samples) < cmd.Repeat {
		var deltas []portDelta
		var burst int64
		for attempt := 1; ; attempt++ {
			var after []PortStatistics
			burst, after, err = cmd.sample(args, address)
			if err != nil {
				return portMatch{}, err
			}
			deltas, err = portDeltas(before, after)
			before = after
			if err == nil {
				break
			}
			if !errors.Is(err, errCounterWentBack) || attempt == 2 {
				return portMatch{}, err
			}
			if args.Verbose {
				fmt.Fprintln(os.Stderr, "a counter went back; measuring again")
			}
		}
		samples = append(samples, deltas)
		bursts = append(bursts, burst)
	}
	deltas := medianDeltas(samples)
	if args.Verbose {
		for _, delta := range deltas {
			fmt.Fprintf(os.Stderr, "%s: port %d sent %d bytes, received %d bytes\n", target, delta.Port, delta.Sent, delta.Received)
		}
	}
	match := matchPort(deltas, median(bursts), cmd.MinRatio)
	match.Target = target
	match.Address = address.IP.String()
	return match, nil
}

// sample sends one burst and reads the counters afterwards; it returns the bytes the burst took on the wire
func (cmd *PortLocateCommand) sample(args *GlobalOptions, address *net.UDPAddr) (int64, []PortStatistics, error) {
	sent, err := sendBurst(address, cmd.Count, cmd.Size, float64(cmd.Rate)*1_000_000)
	if err != nil {
		return 0, nil, fmt.Errorf("sending to %s: %w", address, err)
	}
	time.Sleep(counterSettleDelay)
	after, err := requestPortStatistics(args, cmd.Address)
	return int64(sent) * wireBytes(cmd.Size), after, err
}

// sendUdpBurst sends count datagrams of size payload bytes, paced to bitsPerSecond on the wire. It uses an
// unconnected socket: the target usually answers the closed port with "port unreachable", which would make
// later writes on a connected socket fail. It returns how many datagrams were sent.
func sendUdpBurst(address *net.UDPAddr, count int, size int, bitsPerSecond float64) (int, error) {
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	payload := make([]byte, size)
	interval := time.Duration(float64(wireBytes(size)*8) / bitsPerSecond * float64(time.Second))
	start := time.Now()
	for sent := 0; sent < count; sent++ {
		if _, err = conn.WriteToUDP(payload, address); err != nil {
			return sent, err
		}
		if wait := time.Until(start.Add(time.Duration(sent+1) * interval)); wait > time.Millisecond {
			time.Sleep(wait)
		}
	}
	return count, nil
}

// portDeltas computes how much each port's counters grew; a counter that went back makes the sample unusable
func portDeltas(before []PortStatistics, after []PortStatistics) ([]portDelta, error) {
	if len(before) != len(after) {
		return nil, fmt.Errorf("the switch showed %d ports, then %d", len(before), len(after))
	}
	deltas := make([]portDelta, len(before))
	for i := range before {
		if before[i].Index != after[i].Index {
			return nil, fmt.Errorf("the switch showed port %d, then port %d in its place", before[i].Index, after[i].Index)
		}
		if after[i].BytesSent < before[i].BytesSent || after[i].BytesReceived < before[i].BytesReceived {
			return nil, errCounterWentBack
		}
		deltas[i] = portDelta{
			Port:     before[i].Index,
			Sent:     int64(after[i].BytesSent - before[i].BytesSent),
			Received: int64(after[i].BytesReceived - before[i].BytesReceived),
		}
	}
	return deltas, nil
}

// medianDeltas combines samples port by port, taking the median of each counter's growth
func medianDeltas(samples [][]portDelta) []portDelta {
	combined := make([]portDelta, len(samples[0]))
	for i := range combined {
		sent := make([]int64, len(samples))
		received := make([]int64, len(samples))
		for s, sample := range samples {
			sent[s] = sample[i].Sent
			received[s] = sample[i].Received
		}
		combined[i] = portDelta{Port: samples[0][i].Port, Sent: median(sent), Received: median(received)}
	}
	return combined
}

// median of the values; for an even count, the mean of the middle two
func median(values []int64) int64 {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	middle := len(sorted) / 2
	if len(sorted)%2 == 0 {
		return (sorted[middle-1] + sorted[middle]) / 2
	}
	return sorted[middle]
}

// matchPort picks the port whose Bytes Sent grew most. It is the target's port only if it grew by at least
// minRatio of the burst and no other port grew by more than half as much; otherwise the match is unsure (Port 0).
// The likely uplink is the port whose Bytes Received grew most: the burst came in there.
func matchPort(deltas []portDelta, burstBytes int64, minRatio float64) portMatch {
	bySent := slices.Clone(deltas)
	slices.SortStableFunc(bySent, func(a, b portDelta) int { return cmp.Compare(b.Sent, a.Sent) })
	match := portMatch{BurstBytes: burstBytes, Best: bySent[0], Ratio: ratio(bySent[0].Sent, burstBytes)}
	if len(bySent) > 1 {
		match.Second = &bySent[1]
		match.SecondRatio = ratio(bySent[1].Sent, burstBytes)
	}
	if match.Ratio >= minRatio && (match.Second == nil || 2*match.Second.Sent <= match.Best.Sent) {
		match.Port = match.Best.Port
	}

	uplink := slices.MaxFunc(deltas, func(a, b portDelta) int { return cmp.Compare(a.Received, b.Received) })
	if uplink.Received > 0 {
		match.Uplink = &uplink
		match.UplinkRatio = ratio(uplink.Received, burstBytes)
	}
	return match
}

func ratio(bytes int64, burstBytes int64) float64 {
	if burstBytes == 0 {
		return 0
	}
	return float64(bytes) / float64(burstBytes)
}

func portLocateTable(matches []portMatch) ([]string, [][]string) {
	header := []string{"Target", "Address", "Port", "Bytes Sent (delta)", "Burst Bytes", "Ratio", "Margin", "Second-best Port", "Uplink"}
	var content [][]string
	for _, match := range matches {
		port := "unsure"
		if match.Port != 0 {
			port = strconv.Itoa(match.Port)
		}
		second := "-"
		if match.Second != nil {
			second = strconv.Itoa(match.Second.Port)
		}
		uplink := "-"
		if match.Uplink != nil {
			uplink = strconv.Itoa(match.Uplink.Port)
		}
		content = append(content, []string{
			match.Target,
			match.Address,
			port,
			strconv.FormatInt(match.Best.Sent, 10),
			strconv.FormatInt(match.BurstBytes, 10),
			fmt.Sprintf("%.2f", match.Ratio),
			fmt.Sprintf("%.2f", match.Ratio-match.SecondRatio),
			second,
			uplink,
		})
	}
	return header, content
}
