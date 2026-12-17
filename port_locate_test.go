package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

const testBurst = int64(1000 * (1400 + ethernetOverhead))

func TestMatchPortFindsClearWinnerAndUplink(t *testing.T) {
	deltas := []portDelta{
		{Port: 1, Sent: 12_000, Received: testBurst + 9_000}, // the uplink: the burst came in here
		{Port: 2, Sent: 3_000, Received: 1_000},
		{Port: 3, Sent: testBurst + 4_000, Received: 2_000},
		{Port: 4, Sent: 0, Received: 0},
	}

	match := matchPort(deltas, testBurst, 0.8)

	then.AssertThat(t, match.Port, is.EqualTo(3))
	then.AssertThat(t, match.Best.Sent, is.EqualTo(testBurst+4_000))
	then.AssertThat(t, match.Ratio > 1 && match.Ratio < 1.01, is.True())
	then.AssertThat(t, match.Second.Port, is.EqualTo(1))
	then.AssertThat(t, match.Ratio-match.SecondRatio > 0.99, is.True())
	then.AssertThat(t, match.Uplink.Port, is.EqualTo(1))
	then.AssertThat(t, match.UplinkRatio > 1, is.True())
}

func TestMatchPortIsUnsureWhenTwoPortsAreClose(t *testing.T) {
	deltas := []portDelta{
		{Port: 1, Sent: 0, Received: testBurst},
		{Port: 2, Sent: testBurst, Received: 0},
		{Port: 3, Sent: testBurst * 9 / 10, Received: 0},
	}

	match := matchPort(deltas, testBurst, 0.8)

	then.AssertThat(t, match.Port, is.EqualTo(0))
	then.AssertThat(t, match.Best.Port, is.EqualTo(2))
	then.AssertThat(t, match.Second.Port, is.EqualTo(3))
}

func TestMatchPortIsUnsureBelowMinRatio(t *testing.T) {
	deltas := []portDelta{
		{Port: 1, Sent: 0, Received: testBurst},
		{Port: 2, Sent: testBurst / 2, Received: 0},
	}

	then.AssertThat(t, matchPort(deltas, testBurst, 0.8).Port, is.EqualTo(0))
	then.AssertThat(t, matchPort(deltas, testBurst, 0.4).Port, is.EqualTo(2))
}

func TestMatchPortWithoutTrafficHasNoUplink(t *testing.T) {
	match := matchPort([]portDelta{{Port: 1}, {Port: 2}}, testBurst, 0.8)

	then.AssertThat(t, match.Port, is.EqualTo(0))
	then.AssertThat(t, match.Uplink == nil, is.True())
}

func TestPortDeltas(t *testing.T) {
	before := []PortStatistics{{Index: 1, BytesReceived: 100, BytesSent: 200}, {Index: 2, BytesReceived: 5, BytesSent: 7}}
	after := []PortStatistics{{Index: 1, BytesReceived: 150, BytesSent: 260}, {Index: 2, BytesReceived: 5, BytesSent: 9}}

	deltas, err := portDeltas(before, after)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, deltas, is.EqualTo([]portDelta{{Port: 1, Sent: 60, Received: 50}, {Port: 2, Sent: 2, Received: 0}}))
}

func TestPortDeltasRejectsCounterThatWentBack(t *testing.T) {
	before := []PortStatistics{{Index: 1, BytesReceived: 100, BytesSent: 1 << 40}}
	after := []PortStatistics{{Index: 1, BytesReceived: 150, BytesSent: 10}} // reset or wrapped

	_, err := portDeltas(before, after)

	then.AssertThat(t, err, is.EqualTo(errCounterWentBack))
}

func TestMedianDeltasTakesEachCountersMedian(t *testing.T) {
	samples := [][]portDelta{
		{{Port: 1, Sent: 10, Received: 900}, {Port: 2, Sent: 1000, Received: 1}},
		{{Port: 1, Sent: 500, Received: 1000}, {Port: 2, Sent: 1010, Received: 3}}, // background burst on port 1
		{{Port: 1, Sent: 20, Received: 1100}, {Port: 2, Sent: 990, Received: 2}},
	}

	then.AssertThat(t, medianDeltas(samples), is.EqualTo([]portDelta{{Port: 1, Sent: 20, Received: 1000}, {Port: 2, Sent: 1000, Received: 2}}))
	then.AssertThat(t, median([]int64{4, 1, 3, 2}), is.EqualTo(int64(2)))
}

func TestPortLocateValidation(t *testing.T) {
	cmd := PortLocateCommand{Count: 1000, Size: 1000, Bytes: 10_500, Repeat: 1, MinRatio: 0.8, MaxBytes: 5_000_000, Rate: 5, UdpPort: 9}
	then.AssertThat(t, cmd.validate(), is.Nil())
	then.AssertThat(t, cmd.Count, is.EqualTo(11))

	tooMuch := PortLocateCommand{Count: 1000, Size: 1400, Repeat: 4, MinRatio: 0.8, MaxBytes: 5_000_000, Rate: 5, UdpPort: 9}
	then.AssertThat(t, tooMuch.validate().Error(), is.StringContaining("more than --max-bytes"))

	tooBig := PortLocateCommand{Count: 1, Size: 1473, Repeat: 1, MinRatio: 0.8, MaxBytes: 5_000_000, Rate: 5, UdpPort: 9}
	then.AssertThat(t, tooBig.validate().Error(), is.StringContaining("--size must be between 1 and 1472"))
}

func TestWireBytes(t *testing.T) {
	then.AssertThat(t, wireBytes(1400), is.EqualTo(int64(1446)))
	then.AssertThat(t, wireBytes(1), is.EqualTo(int64(64)))
}

func TestSendUdpBurstSendsEveryDatagram(t *testing.T) {
	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	then.AssertThat(t, err, is.Nil())
	defer listener.Close()
	received := make(chan int)
	go func() {
		count := 0
		buffer := make([]byte, 2000)
		_ = listener.SetReadDeadline(time.Now().Add(5 * time.Second))
		for count < 50 {
			n, _, err := listener.ReadFromUDP(buffer)
			if err != nil {
				break
			}
			if n == 100 {
				count++
			}
		}
		received <- count
	}()

	sent, err := sendUdpBurst(listener.LocalAddr().(*net.UDPAddr), 50, 100, 10_000_000)

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, sent, is.EqualTo(50))
	then.AssertThat(t, <-received, is.EqualTo(50))
}

// fakeStatisticsSwitch serves a GS105PE's or a GS30xEP's portStatistics.cgi from counters that change between reads
type fakeStatisticsSwitch struct {
	model    NetgearModel
	mutex    sync.Mutex
	ports    []PortStatistics
	reads    int
	onRead   func(read int, ports []PortStatistics) // changes the counters before a read is answered
	pages    []string
	datagram []string
	server   *httptest.Server
}

func newFakeStatisticsSwitch(t *testing.T, ports int) *fakeStatisticsSwitch {
	fake := &fakeStatisticsSwitch{model: GS105PE}
	for port := 1; port <= ports; port++ {
		fake.ports = append(fake.ports, PortStatistics{Index: port, BytesReceived: 1 << 33, BytesSent: 1 << 34})
	}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.pages = append(fake.pages, r.Method+" "+r.URL.Path)
		fake.reads++
		if fake.onRead != nil {
			fake.onRead(fake.reads, fake.ports)
		}
		if fake.model == GS105PE {
			_, _ = w.Write([]byte(classicStatisticsPage(fake.ports)))
		} else {
			_, _ = w.Write([]byte(gs30xEPStatisticsPage(fake.ports)))
		}
	}))
	t.Cleanup(fake.server.Close)

	// the burst reaches the switch on port 1 (the uplink) and leaves it on port 3; port 4 has other traffic
	previousSend, previousDelay, previousTunnel := sendBurst, counterSettleDelay, tunnelInterface
	sendBurst = func(address *net.UDPAddr, count int, size int, _ float64) (int, error) {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.datagram = append(fake.datagram, fmt.Sprintf("%d x %d to %s", count, size, address))
		bytes := uint64(int64(count) * wireBytes(size))
		fake.ports[0].BytesReceived += bytes + 3_000
		fake.ports[2].BytesSent += bytes + 500
		fake.ports[3].BytesSent += 40_000
		return count, nil
	}
	counterSettleDelay = 0
	tunnelInterface = func(*net.UDPAddr) string { return "" }
	t.Cleanup(func() { sendBurst, counterSettleDelay, tunnelInterface = previousSend, previousDelay, previousTunnel })
	return fake
}

func (fake *fakeStatisticsSwitch) host() string {
	return strings.TrimPrefix(fake.server.URL, "http://")
}

func classicStatisticsPage(ports []PortStatistics) string {
	page := strings.Builder{}
	page.WriteString(`<html><body><form method="get" action="portStatistics.cgi"><table>`)
	for _, port := range ports {
		page.WriteString(fmt.Sprintf(`<tr class="portID"><td>%d</td>`, port.Index))
		for _, counter := range []uint64{port.BytesReceived, port.BytesSent, port.CrcErrors} {
			page.WriteString(fmt.Sprintf(`<td><input type="hidden" value="%d"><input type="hidden" value="%d"></td>`, counter>>32, counter&0xffffffff))
		}
		page.WriteString("</tr>")
	}
	page.WriteString("</table></form></body></html>")
	return page.String()
}

// gs30xEPStatisticsPage lays the counters out like a GS305EP's or GS308EP's portStatistics.cgi: two inputs per
// counter, in the order of the titles "Bytes Received" (ml711), "Bytes Sent" (ml466) and "CRC Error Packets" (ml563)
func gs30xEPStatisticsPage(ports []PortStatistics) string {
	page := strings.Builder{}
	page.WriteString(`<html><body><ul class='statistic-ul'><li><span>ml578</span><span>ml711</span><span>ml466</span><span>ml563</span></li>`)
	for _, port := range ports {
		page.WriteString(fmt.Sprintf(`<li><span>%d</span><span></span><span></span><span></span></li>`, port.Index))
		for _, counter := range []uint64{port.BytesReceived, port.BytesSent, port.CrcErrors} {
			page.WriteString(fmt.Sprintf(`<input type="hidden" value="%d"><input type="hidden" value="%d">`, counter>>32, counter&0xffffffff))
		}
	}
	page.WriteString("</ul></body></html>")
	return page.String()
}

func runPortLocate(t *testing.T, fake *fakeStatisticsSwitch, cmd PortLocateCommand) (string, error) {
	args := loggedInArgs(t, fake.model, fake.host())
	args.OutputFormat = JsonFormat
	cmd.Address = fake.host()
	if cmd.Count == 0 {
		cmd.Count = 1000
	}
	cmd.Size, cmd.Repeat, cmd.MinRatio, cmd.MaxBytes, cmd.Rate, cmd.UdpPort = 1400, max(cmd.Repeat, 1), 0.8, 5_000_000, 5, 9
	var err error
	output := captureStdout(t, func() { err = cmd.Run(args) })
	return output, err
}

func TestPortLocateOnSimulatedSwitch(t *testing.T) {
	fake := newFakeStatisticsSwitch(t, 5)

	output, err := runPortLocate(t, fake, PortLocateCommand{Targets: []string{"127.0.0.1"}, Repeat: 3})

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, output, is.EqualTo(`{"port_locate":[{"Target":"127.0.0.1","Address":"127.0.0.1","Port":"3","Bytes Sent (delta)":"1446500","Burst Bytes":"1446000","Ratio":"1.00","Margin":"0.97","Second-best Port":"4","Uplink":"1"}]}`+"\n"))
	then.AssertThat(t, fake.reads, is.EqualTo(4)) // one read before the first burst, one after each
	then.AssertThat(t, fake.datagram, is.EqualTo([]string{"1000 x 1400 to 127.0.0.1:9", "1000 x 1400 to 127.0.0.1:9", "1000 x 1400 to 127.0.0.1:9"}))
	for _, page := range fake.pages {
		then.AssertThat(t, page, is.EqualTo("GET /portStatistics.cgi"))
	}
}

func TestPortLocateOnSimulatedGs308ep(t *testing.T) {
	fake := newFakeStatisticsSwitch(t, 8)
	fake.model = GS308EP

	output, err := runPortLocate(t, fake, PortLocateCommand{Targets: []string{"127.0.0.1"}})

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, output, is.StringContaining(`"Port":"3",`))
	then.AssertThat(t, output, is.StringContaining(`"Uplink":"1"`))
}

func TestPortLocateMeasuresAgainAfterCounterReset(t *testing.T) {
	fake := newFakeStatisticsSwitch(t, 5)
	fake.onRead = func(read int, ports []PortStatistics) {
		if read == 2 {
			ports[1].BytesSent = 0 // port 2's counters were cleared during the first burst
		}
	}

	output, err := runPortLocate(t, fake, PortLocateCommand{Targets: []string{"127.0.0.1"}})

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, output, is.StringContaining(`"Port":"3"`))
	then.AssertThat(t, fake.reads, is.EqualTo(3))
	then.AssertThat(t, len(fake.datagram), is.EqualTo(2))
}

func TestPortLocateGivesUpAfterTwoResets(t *testing.T) {
	fake := newFakeStatisticsSwitch(t, 5)
	fake.onRead = func(read int, ports []PortStatistics) {
		if read > 1 {
			ports[1].BytesSent /= 2
		}
	}

	_, err := runPortLocate(t, fake, PortLocateCommand{Targets: []string{"127.0.0.1"}})

	then.AssertThat(t, err.Error(), is.StringContaining("went back"))
	then.AssertThat(t, len(fake.datagram), is.EqualTo(2))
}

func TestPortLocateDryRunSendsNothing(t *testing.T) {
	fake := newFakeStatisticsSwitch(t, 5)

	output, err := runPortLocate(t, fake, PortLocateCommand{Targets: []string{"127.0.0.1"}, DryRun: true})

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, output, is.EqualTo(`{"port_locate_dry_run":[{"Target":"127.0.0.1","Address":"127.0.0.1","Datagrams":"1000","Datagram Size":"1400","Burst Bytes":"1446000","Repeat":"1"}]}`+"\n"))
	then.AssertThat(t, fake.reads, is.EqualTo(1))
	then.AssertThat(t, len(fake.datagram), is.EqualTo(0))
}

func TestPortLocateRejectsModelsWithoutStatistics(t *testing.T) {
	args := &GlobalOptions{model: GS308E, token: "x"}

	err := (&PortLocateCommand{Address: "192.0.2.1", Targets: []string{"127.0.0.1"}, Count: 1, Size: 1400, Repeat: 1, MinRatio: 0.8, MaxBytes: 5_000_000, Rate: 5, UdpPort: 9}).Run(args)

	then.AssertThat(t, err.Error(), is.StringContaining("not supported on the GS308E"))
}

// captureStdout runs run and returns what it printed to stdout
func captureStdout(t *testing.T, run func()) string {
	return captureOutput(t, &os.Stdout, run)
}

// captureOutput runs run and returns what it wrote to *file (os.Stdout or os.Stderr)
func captureOutput(t *testing.T, file **os.File, run func()) string {
	reader, writer, err := os.Pipe()
	then.AssertThat(t, err, is.Nil())
	original := *file
	*file = writer
	output := make(chan string)
	go func() {
		bytes, _ := io.ReadAll(reader)
		output <- string(bytes)
	}()
	run()
	*file = original
	_ = writer.Close()
	return <-output
}

func TestPortLocateWarnsAboutTargetReachedThroughTunnel(t *testing.T) {
	fake := newFakeStatisticsSwitch(t, 5)
	tunnelInterface = func(*net.UDPAddr) string { return "utun11" }

	var err error
	warning := captureOutput(t, &os.Stderr, func() {
		_, err = runPortLocate(t, fake, PortLocateCommand{Targets: []string{"127.0.0.1"}})
	})

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, warning, is.StringContaining("127.0.0.1 is reached through utun11, a VPN or other tunnel"))
}

func TestTunnelInterfaceToIgnoresOrdinaryInterfaces(t *testing.T) {
	then.AssertThat(t, tunnelInterfaceTo(&net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9}), is.EqualTo(""))
}
