// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2024-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package ping

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"sync"
	"time"

	"github.com/Lexer747/acci-ping/utils/errors"

	"golang.org/x/net/icmp"
)

type Ping struct {
	echoType   icmp.Type
	echoReply  icmp.Type
	connect    *icmp.PacketConn
	addresses  *queryCache
	rate       *rate
	currentURL string
	addrType   addressType
	protocol   int
	timeout    time.Duration
	id         uint16
}

// NewPing constructs a new Ping client which can perform accurate ping measurements. Either with
// [Ping.OneShot] or [Ping.CreateChannel], [Ping.OneShot] is best if a long lived client is undesired and will
// simply block while a single ping is sent to the given URL. [Ping.CreateChannel] creates a go channel which
// can be switched on to get consistent packets from the given URL.
//
// The [Ping.CreateChannel] handles things like:
//   - The URL changing IP address (load balancing)
//   - rate limiting this client
func NewPing() *Ping {
	// This is probably overkill, but we do expose this number to the public internet so might as-well use
	// this over math/rand. This is often to be recommended to be set as `pid` since this will allow more than
	// one client to work on the same machine. However pids can be larger than a u16 (see PID_MAX_LIMIT) which
	// means this doesn't hold due to overflow, furthermore this client isn't actually implemented to check
	// the return values, according to RFC the message body should be copied from the request into the
	// response payload, therefore it is our responsibility to match packets.
	b := [2]byte{}
	_, _ = rand.Read(b[:]) // Read from rand never returns an error
	seed := binary.LittleEndian.Uint16(b[:])
	return &Ping{
		id:        seed,
		addresses: &queryCache{m: &sync.Mutex{}, maxDrops: 3},
	}
}

func (p *Ping) LastIP() string {
	return p.addresses.GetLastIP()
}

// OneShot returns the time take for a ping to be replied too, or error if something went wrong.
func (p *Ping) OneShot(url string) (time.Duration, error) {
	dnsTimeout, cancel := context.WithTimeoutCause(context.Background(), time.Second, pingTimeout{Duration: 100 * time.Millisecond})
	defer cancel()

	selectedIP, closer, err := p.resolveOnce(dnsTimeout, url)
	if err != nil {
		return 0, err
	}
	defer closer()

	raw, err := p.makeOutgoingPacket(1)
	if err != nil {
		return 0, errors.Wrapf(err, "couldn't create outgoing %q packet", url)
	}

	// Actually write the echo request onto the connection:
	err = p.writeEcho(selectedIP, raw)
	if err != nil {
		return 0, err
	}
	begin := time.Now()

	// Now wait for the result
	p.timeout = time.Second
	buffer := make([]byte, 255)
	n, err := p.pingRead(context.Background(), begin.Add(p.timeout), buffer)
	duration := time.Since(begin)
	if err != nil {
		return duration, errors.Wrapf(err, "couldn't read packet from %q", url)
	}
	received, err := icmp.ParseMessage(p.protocol, buffer[:n])
	if err != nil {
		return duration, errors.Wrapf(err, "couldn't parse raw packet from %q, %+v", url, received)
	}
	switch received.Type {
	case p.echoReply:
		return duration, nil
	default:
		return duration, errors.Errorf("Didn't receive a good message back from %q, got Code: %d", url, received.Code)
	}
}

// CreateChannel returns a channel of asynchronous ping results at the frequency of at most [rate], it may be
// slower is the network latency is larger than rate. Network error's are handled gracefully and will be on
// the channel as dropped packets, this function only returns an error if the internal state could not be
// configured or networking is completely disabled on this client.
func (p *Ping) CreateChannel(
	ctx context.Context,
	url string,
	rate PingsPerMinute,
	channelSize int,
) (<-chan PingResults, error) {
	result, _, err := p.CreateFlexibleChannel(ctx, url, rate, channelSize)
	return result, err
}

// PingsPerMinute represents how many pings per minute the [Ping] should target when [Ping.OneShot],
// [Ping.CreateChannel] or [Ping.CreateFlexibleChannel] is called. Use [AsFastAsPossible] or
// [NewPingsPerMinute] to create a [PingsPerMinute].
type PingsPerMinute struct {
	v float64
}

func AsFastAsPossible() PingsPerMinute {
	return PingsPerMinute{v: 0}
}

// NewPingsPerMinute less than 0 is treated as [AsFastAsPossible].
func NewPingsPerMinute(ppm float64) PingsPerMinute {
	if ppm < 0 {
		return PingsPerMinute{v: 0}
	}
	return PingsPerMinute{v: ppm}
}

// CreateFlexibleChannel is similar to [Ping.CreateChannel] but the speed of the channel can be updated by the
// second returned channel. Using [Speed].
func (p *Ping) CreateFlexibleChannel(
	ctx context.Context,
	url string,
	initialRate PingsPerMinute,
	channelSize int,
) (<-chan PingResults, chan<- Speed, error) {
	p.timeout = ReplyTimeout
	p.rate = newRate(initialRate)

	closer, err := p.resolveAndListen(ctx, url)
	if err != nil {
		return nil, nil, err
	}
	initialRateLimit := p.rate.ticker()

	client := make(chan PingResults, channelSize)
	speedChannel := make(chan Speed, channelSize)
	p.startChannel(ctx, client, closer, url, initialRateLimit, speedChannel)
	return client, speedChannel, nil
}

// resolveOnce finds an IP address for the url and creates a listener suitable for that address, without any
// retrying.
func (p *Ping) resolveOnce(ctx context.Context, url string) (selected *addr, closer func(), err error) {
	proof := p.addresses.Lock()
	defer p.addresses.Unlock(proof)

	// First find the IP addresses we could ping, this determines which underlying socket types are usable so
	// we need to do this before listening.
	err = p.addresses._DNSQuery(ctx, proof, url)
	if err != nil {
		return nil, nil, err
	}
	closer, err = p.startListening(url, p.addresses.ipsLockFree(proof))
	if err != nil {
		return nil, nil, err
	}
	p.addresses.socketedLockFree(proof, p.addrType)
	// The addresses are all fresh, so this [!ok] case can't happen
	selected, _ = p.addresses.getLockFree(proof)
	return selected, closer, nil
}

// resolveAndListen blocks the main thread to init the addresses for the first time (most consumers will want
// to have a [queryCache.GetLastIP] value as soon as [Ping.CreateFlexibleChannel] returns), then creates a
// listener suitable for those addresses. If DNS fails this isn't an error, the main loop does the retrying.
func (p *Ping) resolveAndListen(ctx context.Context, url string) (closer func(), err error) {
	dnsTimeout, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	proof := p.addresses.Lock()
	defer p.addresses.Unlock(proof)
	dnsErr := p.addresses._DNSQuery(dnsTimeout, proof, url)
	if dnsErr != nil {
		// Leave the cache empty so that the main loop will retry, and listen on any socket for now.
		p.addresses.clearLockFree(proof)
	}
	closer, err = p.startListening(url, p.addresses.ipsLockFree(proof))
	if err != nil {
		return nil, err
	}
	if dnsErr == nil {
		p.addresses.socketedLockFree(proof, p.addrType)
	}
	return closer, nil
}

type PingResults struct {
	// InternalErr represents some problem with [ping] package internal state which didn't gracefully handle
	// some network problem. Other network problems which are expected and represent dropped packets **should
	// be** handled gracefully and will be reported in the [PingDataPoint] field in the [Dropped].
	InternalErr error
	// Data is the data about this ping, containing the time taken for round trip or details if the packet was
	// dropped.
	Data PingDataPoint
	// IP is the address which this ping result was achieved from.
	IP net.IP
	// Period is the target time between pings when this ping was sent, 0 is as fast as possible. Only
	// meaningful if [RateEvent] isn't [RateUnknown].
	Period time.Duration
	// RateEvent is how the [Period] compares to the previous ping.
	RateEvent RateEvent
}

type PingDataPoint struct {
	Timestamp  time.Time
	Duration   time.Duration
	DropReason Dropped
}

// Dropped are written to disk, only append new reasons to the end. It's an enumeration of reasons a ping
// question/answer.
type Dropped byte

const (
	NotDropped Dropped = iota
	Timeout
	DNSFailure
	BadResponse
	// InternalError means the ping couldn't be sent or its reply couldn't be read, see
	// [PingResults.InternalErr] for the cause.
	InternalError
	// DestinationUnreachable means a node along the way told us that the ping couldn't be delivered.
	DestinationUnreachable
	// TimeExceeded means a router along the way discarded the ping because its TTL (hop limit) ran out, this
	// is usually a routing loop. Not to be confused with [Timeout] where we never heard anything back.
	TimeExceeded
)
const (
	TestDrop Dropped = 0xfe
)

type Speed byte

const (
	Faster Speed = iota
	Slower
	Fastest
)

func (s Speed) Delta(duration time.Duration) time.Duration {
	switch s {
	case Faster:
		return duration - (250 * time.Millisecond)
	case Slower:
		return duration + (250 * time.Millisecond)
	case Fastest:
		return 0
	default:
		panic("exhaustive:enforce")
	}
}

func (s Speed) String() string {
	switch s {
	case Faster:
		return "Faster"
	case Slower:
		return "Slower"
	case Fastest:
		return "Fastest"
	default:
		panic("exhaustive:enforce")
	}
}

func (p PingResults) String() string {
	switch {
	case p.IP == nil && p.InternalErr == nil:
		return "DNS Failure could not get IP"
	case p.InternalErr != nil:
		return "Internal API Error " + timestampString(p.Data) + " reason " + p.InternalErr.Error()
	default:
		return p.IP.String() + " | " + p.Data.String()
	}
}

func (p PingDataPoint) String() string {
	if p.Good() {
		return fmt.Sprintf("%s | %s", timestampString(p), p.Duration.String())
	}
	return fmt.Sprintf("%s | DROPPED, reason %q", timestampString(p), p.DropReason.String())
}

func (p PingDataPoint) Dropped() bool {
	return p.DropReason != NotDropped
}
func (p PingDataPoint) Good() bool {
	return p.DropReason == NotDropped
}
func (p PingDataPoint) Equal(other PingDataPoint) bool {
	return p.Duration == other.Duration && p.Timestamp.Equal(other.Timestamp) && p.DropReason == other.DropReason
}

func PingsPerMinuteToDuration(pingsPerMinute PingsPerMinute) time.Duration {
	if pingsPerMinute.v == 0 {
		return 0
	}
	gapBetweenPings := math.Round((60 * 1000) / pingsPerMinute.v)
	return time.Millisecond * time.Duration(gapBetweenPings)
}
