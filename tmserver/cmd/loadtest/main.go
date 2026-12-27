// Command loadtest drives fake players against a TEST server and reports reply
// latency and dropped connections. Accounts load0000.. must already exist.
// Each bot logs in, creates a character if needed, enters the world, walks once
// a second and probes the server every five.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LoKs00Dev/neworldwyd/tmserver/internal/protocol"
)

var (
	inWorld, failed, dropped atomic.Int64
	bytesIn, movesSeen       atomic.Int64
	mu                       sync.Mutex
	probes, logins           []time.Duration
	failures                 = map[string]int{}
)

func main() {
	addr := flag.String("addr", "tmserver:8281", "game server")
	n := flag.Int("n", 50, "bots")
	rate := flag.Int("rate", 20, "new bots per second")
	dur := flag.Duration("for", time.Minute, "time in the world after the ramp")
	flag.Parse()

	stop := time.Now().Add(time.Duration(*n / *rate)*time.Second + *dur)
	var wg sync.WaitGroup
	for i := range *n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := bot(*addr, i, stop); err != nil {
				mu.Lock()
				failures[err.Error()]++
				mu.Unlock()
			}
		}()
		time.Sleep(time.Second / time.Duration(*rate))
	}
	wg.Wait()

	mu.Lock()
	defer mu.Unlock()
	fmt.Printf("bots=%d entered=%d failed=%d dropped=%d recv=%.1fMB\n",
		*n, inWorld.Load(), failed.Load(), dropped.Load(), float64(bytesIn.Load())/1e6)
	fmt.Printf("moves relayed to bots=%d\n", movesSeen.Load())
	report("login to world", logins)
	report("reply latency", probes)
	for msg, c := range failures {
		fmt.Printf("  %dx %s\n", c, msg)
	}
	if failed.Load()+dropped.Load() > 0 {
		os.Exit(1)
	}
}

func report(name string, d []time.Duration) {
	if len(d) == 0 {
		fmt.Printf("%s: no samples\n", name)
		return
	}
	slices.Sort(d)
	at := func(p int) time.Duration { return d[(len(d)-1)*p/100].Round(time.Millisecond) }
	fmt.Printf("%s: n=%d p50=%v p95=%v p99=%v max=%v\n", name, len(d), at(50), at(95), at(99), at(100))
}

type client struct {
	net.Conn
	start time.Time
	// skew is server tick minus local ms. The server drops any step whose
	// ClientTick is outside its own clock window.
	skew *atomic.Int64
}

func (c client) send(t protocol.Type, payload []byte) error {
	wire, err := protocol.Encode(protocol.Header{Type: t, ClientTick: uint32(time.Since(c.start).Milliseconds() + c.skew.Load())}, payload, uint8(rand.IntN(256)))
	if err != nil {
		return err
	}
	_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second)) // a failed deadline shows up in Write
	_, err = c.Write(wire)
	return err
}

func (c client) read() (protocol.Type, []byte, error) {
	var sz [2]byte
	if _, err := io.ReadFull(c, sz[:]); err != nil {
		return 0, nil, err
	}
	n := int(binary.LittleEndian.Uint16(sz[:]))
	if n < 2 {
		return 0, nil, fmt.Errorf("bad frame size %d", n)
	}
	buf := make([]byte, n)
	copy(buf, sz[:])
	if _, err := io.ReadFull(c, buf[2:]); err != nil {
		return 0, nil, err
	}
	bytesIn.Add(int64(n))
	h, payload, _, err := protocol.Decode(buf)
	if err == nil && h.ClientTick != 0 && h.ClientTick != protocol.SkipCheckTick {
		c.skew.Store(int64(h.ClientTick) - time.Since(c.start).Milliseconds())
	}
	if h.Type == protocol.MsgAction {
		movesSeen.Add(1)
	}
	return h.Type, payload, err
}

// await reads until one of the wanted types arrives.
func (c client) await(step string, want ...protocol.Type) ([]byte, error) {
	_ = c.SetReadDeadline(time.Now().Add(30 * time.Second)) // a failed deadline shows up in read
	for {
		t, p, err := c.read()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", step, unwrapNet(err))
		}
		if slices.Contains(want, t) {
			return p, nil
		}
	}
}

// unwrapNet drops the addresses so equal failures group together.
func unwrapNet(err error) error {
	if oe, ok := err.(*net.OpError); ok {
		return oe.Err
	}
	return err
}

func bot(addr string, i int, stop time.Time) (err error) {
	entered := false
	defer func() {
		if err != nil && !entered {
			failed.Add(1)
		}
	}()
	begin := time.Now()
	conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		return fmt.Errorf("dial: %w", unwrapNet(err))
	}
	defer func() { _ = conn.Close() }()
	c := client{conn, begin, new(atomic.Int64)}
	var ic [4]byte
	binary.LittleEndian.PutUint32(ic[:], protocol.InitCode)
	if _, err := c.Write(ic[:]); err != nil {
		return err
	}

	var login protocol.MsgAccountLoginBody
	copy(login.AccountName[:], fmt.Sprintf("load%04d", i))
	copy(login.AccountPassword[:], "loadpass1")
	login.ClientVersion = 12000
	if err := c.send(protocol.MsgAccountLogin, login.Encode()); err != nil {
		return err
	}
	if _, err := c.await("login", protocol.MsgCNFAccountLogin); err != nil {
		return err
	}
	var pin protocol.MsgAccountSecureBody
	copy(pin.NumericToken[:], "1234")
	if err := c.send(protocol.MsgAccountSecure, pin.Encode()); err != nil {
		return err
	}
	if _, err := c.await("pin", protocol.MsgAccountSecure); err != nil {
		return err
	}
	create := protocol.MsgCreateCharacterBody{Slot: 0, MobClass: int32(i % 4)}
	copy(create.MobName[:], fmt.Sprintf("Load%04d", i))
	if err := c.send(protocol.MsgCreateCharacter, create.Encode()); err != nil {
		return err
	}
	// A second run finds the character already there and gets the Fail.
	if _, err := c.await("create", protocol.MsgCNFNewCharacter, protocol.MsgNewCharacterFail); err != nil {
		return err
	}
	if err := c.send(protocol.MsgCharacterLogin, (&protocol.MsgCharacterLoginBody{}).Encode()); err != nil {
		return err
	}
	p, err := c.await("enter world", protocol.MsgCNFCharacterLogin)
	if err != nil {
		return err
	}
	if len(p) < 4 {
		return fmt.Errorf("enter world: short packet")
	}
	x, y := int16(binary.LittleEndian.Uint16(p)), int16(binary.LittleEndian.Uint16(p[2:]))
	entered = true
	inWorld.Add(1)
	mu.Lock()
	logins = append(logins, time.Since(begin))
	mu.Unlock()

	// Reader: everything must be drained; a panel message answers the probe.
	var probeAt atomic.Int64
	lost := make(chan error, 1)
	_ = c.SetReadDeadline(stop.Add(30 * time.Second))
	go func() {
		for {
			t, _, err := c.read()
			if err != nil {
				lost <- err
				return
			}
			if t == protocol.MsgMessagePanel {
				if at := probeAt.Swap(0); at != 0 {
					d := time.Since(time.Unix(0, at))
					mu.Lock()
					probes = append(probes, d)
					mu.Unlock()
				}
			}
		}
	}()

	var probe protocol.MsgWhisperBody
	copy(probe.MobName[:], "Zznobody")
	probe.String = append(bytes.Repeat([]byte{'a'}, 2), 0)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	homeX, homeY := x, y
	for n := 0; time.Now().Before(stop); n++ {
		select {
		case err := <-lost:
			dropped.Add(1)
			return fmt.Errorf("dropped in world: %w", unwrapNet(err))
		case <-tick.C:
		}
		move := protocol.MsgActionBody{PosX: x, PosY: y, Speed: 2}
		x, y = homeX+int16(rand.IntN(7)-3), homeY+int16(rand.IntN(7)-3)
		move.TargetX, move.TargetY = x, y
		if err := c.send(protocol.MsgAction, move.Encode()); err != nil {
			dropped.Add(1)
			return fmt.Errorf("send move: %w", unwrapNet(err))
		}
		if n%5 == i%5 {
			probeAt.CompareAndSwap(0, time.Now().UnixNano())
			if err := c.send(protocol.MsgMessageWhisper, probe.Encode()); err != nil {
				dropped.Add(1)
				return fmt.Errorf("send probe: %w", unwrapNet(err))
			}
		}
	}
	return nil
}
