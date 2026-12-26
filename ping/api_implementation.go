// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2024-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package ping

import (
	"context"
	"net"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Lexer747/acci-ping/utils/bytes"
	"github.com/Lexer747/acci-ping/utils/crash"
	"github.com/Lexer747/acci-ping/utils/errors"
	"github.com/Lexer747/acci-ping/utils/sliceutils"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

func timestampString(p PingDataPoint) string {
	return p.Timestamp.Format(time.RFC3339Nano)
}

func (p *Ping) startChannel(
	ctx context.Context,
	client chan<- PingResults,
	closer func(),
	url string,
	initialRateLimit *time.Ticker,
	speedChannel <-chan Speed,
) {
	run := func() {
		rateLimit := initialRateLimit
		defer close(client)
		defer closer()
		var seq uint16
		buffer := make([]byte, 255)
		for {
			timestamp := time.Now()

			ip, newCloser := p.dnsRetry(ctx, url, client, timestamp, rateLimit, closer)
			if newCloser != nil {
				defer newCloser()
				closer = newCloser
				// Reset the timestamp, we were stuck in DNS for too long
				timestamp = time.Now()
			}
			if ctx.Err() != nil {
				// context was cancelled while DNS, just return
				return
			}

			result := p.pingOnce(ctx, timestamp, ip, seq, buffer)
			if result.InternalErr != nil && ctx.Err() != nil {
				// The ping was interrupted by our own cancellation, that's not a real dropped packet so don't
				// report it.
				return
			}
			client <- p.rate.addTo(result)
			if result.Data.Dropped() {
				// Keep track of this address as maybe being unreliable
				p.addresses.Dropped(ip)
			}
			seq++ // Deliberate wrap-around
		WAITING:
			select {
			case <-ctx.Done():
				return
			case newSpeed := <-speedChannel:
				if rateLimit != nil {
					rateLimit.Stop()
				}
				p.rate.change(newSpeed)
				rateLimit = p.rate.ticker()
				// receiving input on this channel shouldn't trigger another network request
				goto WAITING
			default:
				if rateLimit != nil {
					// This throttles us if required, it will also drop ticks if we are pinging something very slow
					<-rateLimit.C
				}
			}
		}
	}
	crash.Go(run)
}

// internalErr is reported as a dropped packet, so that consumers which only look at the [PingDataPoint] (e.g.
// the graph) don't treat the error as a good packet with a duration of 0.
func internalErr(IP net.IP, Timestamp time.Time, err error) PingResults {
	return PingResults{
		Data: PingDataPoint{
			Timestamp:  Timestamp,
			DropReason: InternalError,
		},
		IP:          IP,
		InternalErr: err,
	}
}

func packetLoss(IP net.IP, Timestamp time.Time, Reason Dropped) PingResults {
	return PingResults{
		Data: PingDataPoint{
			Timestamp:  Timestamp,
			DropReason: Reason,
		},
		IP: IP,
	}
}

func goodPacket(IP net.IP, Duration time.Duration, Timestamp time.Time) PingResults {
	return PingResults{
		Data: PingDataPoint{
			Duration:   Duration,
			Timestamp:  Timestamp,
			DropReason: NotDropped,
		},
		IP: IP,
	}
}

// pingOnce performs a single ping to the already discovered IP, using the buffer as a scratch buffer. All
// errors are part of the result.
func (p *Ping) pingOnce(
	ctx context.Context,
	timestamp time.Time,
	selected *addr,
	seq uint16,
	buffer []byte,
) PingResults {
	// Can gain some speed here by not remaking this each time, only to change the sequence number.
	raw, err := p.makeOutgoingPacket(seq)
	if err != nil {
		return internalErr(selected.ip, timestamp, err)
	}

	// Actually write the echo request onto the connection:
	err = p.writeEcho(selected, raw)
	if err != nil {
		return internalErr(selected.ip, timestamp, err)
	}
	begin := time.Now()
	n, err := p.pingRead(ctx, begin.Add(p.timeout), buffer)
	duration := time.Since(begin)
	var timeout pingTimeout
	if err != nil && errors.As(err, &timeout) {
		return packetLoss(selected.ip, timestamp, Timeout)
	} else if err != nil {
		return internalErr(selected.ip, timestamp, errors.Wrapf(err, "couldn't read packet from %q", p.currentURL))
	}
	received, err := icmp.ParseMessage(p.protocol, buffer[:n])
	if err != nil {
		err = errors.Wrapf(err, "couldn't parse raw packet from %q, %+v", p.currentURL, received)
		return internalErr(selected.ip, timestamp, err)
	}
	// Clear the buffer for next packet
	defer bytes.Clear(buffer, n)
	reason, err := checkReply(received, p.echoReply, seq)
	switch {
	case err != nil:
		return internalErr(selected.ip, timestamp, errors.Wrapf(err, "bad reply from %q", p.currentURL))
	case reason != NotDropped:
		return packetLoss(selected.ip, timestamp, reason)
	default:
		return goodPacket(selected.ip, duration, timestamp)
	}
}

// checkReply determines if the message is the reply to the echo request with the given sequence number,
// returning [NotDropped] if so. An error is returned for messages we don't know how to interpret.
func checkReply(received *icmp.Message, echoReply icmp.Type, seq uint16) (Dropped, error) {
	switch body := received.Body.(type) {
	case *icmp.Echo:
		if body.Seq == int(seq) && received.Type == echoReply {
			return NotDropped, nil
		}
		return BadResponse, nil
	case *icmp.DstUnreach:
		return DestinationUnreachable, nil
	case *icmp.TimeExceeded:
		return TimeExceeded, nil
	default:
		return NotDropped, errors.Errorf("unexpected ICMP message %+v", received)
	}
}

type pingTimeout struct {
	time.Duration
}

func (pt pingTimeout) Error() string { return "PingTimeout {" + pt.String() + "}" }
func (pt pingTimeout) Unwrap() error { return os.ErrDeadlineExceeded }

// providing [pingTimeout.Unwrap] lets calles use normal [errors.Is] to determine if a socket/os
// level timeout has occurred instead of a user cancellation.

// pingRead performs a single blocking read from the connection, bounded by [deadline]. Expiring the
// deadline aborts the read at the socket, so a timed-out read never leaks a reader goroutine nor
// steals the reply belonging to a subsequent ping. A cancellation of [ctx] also unblocks the read
// by collapsing the deadline, and is surfaced as the context's cause; a genuine timeout is surfaced
// as the package's [pingTimeout] sentinel.
func (p *Ping) pingRead(ctx context.Context, deadline time.Time, buffer []byte) (int, error) {
	err := p.connect.SetReadDeadline(deadline)
	if err != nil {
		return 0, err
	}
	stop := context.AfterFunc(ctx, func() {
		// Collapse the deadline so the in-flight ReadFrom returns immediately on cancellation.
		_ = p.connect.SetReadDeadline(time.Now())
	})
	defer stop()
	n, _, err := p.connect.ReadFrom(buffer)
	switch {
	case err == nil:
		return n, nil
	case ctx.Err() != nil:
		// Parent asked us to stop; surface its cause rather than a spurious timeout.
		return 0, context.Cause(ctx)
	case errors.Is(err, os.ErrDeadlineExceeded):
		return 0, pingTimeout{Duration: p.timeout}
	default:
		return n, err
	}
}

func (p *Ping) makeOutgoingPacket(seq uint16) ([]byte, error) {
	outGoingPacket := icmp.Message{
		Type: p.echoType,
		Body: &icmp.Echo{
			// This identifier is purely to help distinguish other ongoing echos since we are listening on the
			// broad cast. Its a u16 in the spec, as is the Seq.
			ID:   int(p.id),
			Seq:  int(seq),
			Data: []byte("# acci-ping #"), // Something small but identifiable should someone want to block this traffic
		},
	}
	raw, err := outGoingPacket.Marshal(nil)
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func (p *Ping) writeEcho(selectedIP *addr, raw []byte) error {
	_, err := p.connect.WriteTo(raw, selectedIP.Get())
	if err != nil {
		return errors.Wrapf(err, "couldn't write packet to connection %q", p.currentURL)
	}
	return nil
}

// startListening opens a socket which is able to reach at least one of [ips], if [ips] is empty then any
// socket type is used.
func (p *Ping) startListening(url string, ips []net.IP) (closer func(), err error) {
	p.connect, p.addrType, err = p.evalListeningOptions(ips)
	p.currentURL = url
	if err != nil {
		return nil, errors.Wrapf(err, "couldn't listen")
	}
	p.determineEchoType()
	return func() {
		p.connect.Close()
		p.currentURL = ""
	}, nil
}

// determineEchoType should only be called once [p.addrType] is set.
func (p *Ping) determineEchoType() {
	switch p.addrType {
	case _IP4, _UDP4:
		p.protocol = protocolICMP
		p.echoType = ipv4.ICMPTypeEcho
		p.echoReply = ipv4.ICMPTypeEchoReply
	case _IP6, _UDP6:
		p.protocol = protocolIPv6ICMP
		p.echoType = ipv6.ICMPTypeEchoRequest
		p.echoReply = ipv6.ICMPTypeEchoReply
	case _UNRESOLVED:
		panic(" _UNRESOLVED, bug in startListening, did not set listening type")
	default:
		panic("determineEchoType, exhaustive:enforce")
	}
}

func (p *Ping) evalListeningOptions(ips []net.IP) (*icmp.PacketConn, addressType, error) {
	errs := []error{}
	for _, listenCfg := range listenList {
		if len(ips) > 0 && !slices.ContainsFunc(ips, listenCfg.supports) {
			continue
		}
		conn, err := icmp.ListenPacket(listenCfg.network, listenCfg.address)
		if conn != nil && err == nil {
			return conn, listenCfg.addressType, nil
		}
		errs = append(errs, errors.Wrapf(err, "%s %s", listenCfg.network, listenCfg.address))
	}
	strs := sliceutils.Map(errs, func(e error) string {
		return "- " + e.Error()
	})
	return nil, 0, errors.New("couldn't listen for ping packets:\n" + strings.Join(strs, "\n"))
}

var ipv4ListenAddr = net.IPv4zero
var ipv6ListenAddr = net.IPv6zero

var listenList = []listenerConfig{
	{network: "udp4", address: ipv4ListenAddr.String(), addressType: _UDP4},
	{network: "udp6", address: ipv6ListenAddr.String(), addressType: _UDP6},
	{network: "ip4:1", address: ipv4ListenAddr.String(), addressType: _IP4},
	{network: "ip6:ipv6-icmp", address: ipv6ListenAddr.String(), addressType: _IP6},

	// TODO support a user supplied source address (instead of the zero address), to pick which interface to
	// ping from.
}

type listenerConfig struct {
	network, address string
	addressType
}

type addressType int

// We use underscores here because we don't want to export these constants, but uppercase makes for better
// acronyms - staticcheck doesn't agree with us.
//
//nolint:staticcheck
const (
	_UNRESOLVED addressType = 0

	_IP4  addressType = 1
	_UDP4 addressType = 2
	_IP6  addressType = 3
	_UDP6 addressType = 4
)

// supports returns true if a socket of this type can send packets to the given IP.
func (at addressType) supports(ip net.IP) bool {
	switch at {
	case _IP4, _UDP4:
		return isIpv4(ip)
	case _IP6, _UDP6:
		return isIpv6(ip)
	case _UNRESOLVED:
		return true
	default:
		panic("unknown socket type (exhaustive:enforce)")
	}
}
