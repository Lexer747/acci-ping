// Use of this source code is governed by a GPL-2 license that can be found in the LICENSE file.
//
// Copyright 2024-2026 Lexer747
//
// SPDX-License-Identifier: GPL-2.0-only

package ping

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Lexer747/acci-ping/utils/check"
	"github.com/Lexer747/acci-ping/utils/errors"
	"github.com/Lexer747/acci-ping/utils/sliceutils"
	"github.com/Lexer747/acci-ping/utils/syncutils"
)

// queryCache provides an interface for Ping to consume in which we respect the wishes of the servers we are
// causing load on, if they provide more than one address we should pick one at "random". Given we will re-use
// addresses from an original query we do the easier job of just round-robin.
//
// Thread safe.
type queryCache struct {
	m        *sync.Mutex
	store    []queryCacheItem
	index    int
	maxDrops uint
}

type queryCacheLock struct{}

// queryCacheLockFree is a compile time proof that the lock of a [queryCache] was acquired, every method which
// doesn't lock for itself requires one. See [syncutils.LockGuard].
type queryCacheLockFree *syncutils.LockGuard[queryCacheLock]

func (q *queryCache) Lock() queryCacheLockFree {
	q.m.Lock()
	return syncutils.New[queryCacheLock](q.m)
}

func (q *queryCache) Unlock(proof queryCacheLockFree) {
	q.m.Unlock()
}

// GetLastIP will return the last IP address this cache used, formatted according to [net.IP.String].
func (q *queryCache) GetLastIP() string {
	proof := q.Lock()
	defer q.Unlock(proof)
	if len(q.store) > 0 {
		return q.store[q.index].addr.String()
	}
	return "<no ip>"
}

// Get will return an IP for use which is not considered stale and true. If the cache is exhausted an all IPs
// are stale then it will return nil and false.
func (q *queryCache) Get() (*addr, bool) {
	proof := q.Lock()
	defer q.Unlock(proof)
	return q.getLockFree(proof)
}

// Dropped tells this cache that the passed IP dropped a packet. Once enough drops have occurred for a given
// IP in the cache then the cache will consider that IP stale. Panic's if the IP isn't in the cache.
func (q *queryCache) Dropped(addr *addr) {
	proof := q.Lock()
	defer q.Unlock(proof)
	// We could keep the cache sorted and use binary searches, but for now we consider this a cold path and so
	// do not optimise for it.
	index := slices.IndexFunc(q.store, func(q queryCacheItem) bool {
		return q.addr.Equal(addr.ip)
	})
	check.Check(index != -1, "Unknown IP")

	// Now perform the update
	cur := q.store[index]
	stale := cur.dropCount > q.maxDrops
	q.store[q.index] = queryCacheItem{
		addr:      cur.addr,
		stale:     stale,
		dropCount: cur.dropCount + 1,
	}
}

// setLockFree replaces all the addresses in the cache.
func (q *queryCache) setLockFree(proof queryCacheLockFree, store []queryCacheItem) {
	// reset the index, the length may have changed
	q.index = 0
	q.store = store
}

// clearLockFree empties the cache, so that the next [queryCache.getLockFree] will report no IPs.
func (q *queryCache) clearLockFree(proof queryCacheLockFree) {
	q.setLockFree(proof, nil)
}

// socketedLockFree narrows the cache to only the addresses which can be reached by the socket type we're
// listening with. The caller must have picked [addrType] based on [queryCache.ipsLockFree], see
// [Ping.startListening], so at least one address will always remain.
func (q *queryCache) socketedLockFree(proof queryCacheLockFree, addrType addressType) {
	check.Check(addrType != _UNRESOLVED, "cannot socket query cache to _UNRESOLVED")

	results := make([]queryCacheItem, 0, len(q.store))
	for _, item := range q.store {
		if addrType.supports(item.addr.ip) {
			results = append(results, queryCacheItem{addr: New(addrType, item.addr.ip)})
		}
	}
	check.Check(len(results) > 0, "listening socket type doesn't support any of the resolved addresses")
	q.setLockFree(proof, results)
}

func (q *queryCache) ipsLockFree(proof queryCacheLockFree) []net.IP {
	return sliceutils.Map(q.store, func(item queryCacheItem) net.IP { return item.addr.ip })
}

func (q *queryCache) getLockFree(proof queryCacheLockFree) (*addr, bool) {
	if len(q.store) == 0 {
		// store is empty
		return nil, false
	}

	// iterate the cache, returning the first IP which isn't stale.
	start := q.index
	for {
		if r := q.store[q.index]; !r.stale {
			return r.addr, true
		}
		// this index was stale, advance the internal index.
		q.advanceLockFree(proof)
		// exit the loop if we went back to the start
		if q.index == start {
			break
		}
	}
	// No non-stale IPs found
	return nil, false
}

func (q *queryCache) advanceLockFree(proof queryCacheLockFree) {
	q.index = (q.index + 1) % len(q.store)
}

type queryCacheItem struct {
	addr      *addr
	stale     bool
	dropCount uint
}

func (qci queryCacheItem) String() string {
	var b strings.Builder
	b.WriteString("[")
	b.WriteString(qci.addr.String())
	if qci.stale {
		b.WriteString(", stale")
	} else {
		b.WriteString(", fresh")
	}
	fmt.Fprintf(&b, ", %d]", qci.dropCount)
	return b.String()
}

// _DNSQuery builds a new [ping.queryCache] for a given URL. If no valid addresses are found then an error is
// returned. The max drops specifies to the cache how many dropped packets an address is allowed before we
// consider that address too un-reliable, services may rotate their addresses in which case this cache will
// clear itself of these now defunct addresses. If maxDrops is 0, then only a single dropped packet will mean
// the address is considered stale.
//
// The addresses are [_UNRESOLVED] until [queryCache.socketedLockFree] is called.
func (q *queryCache) _DNSQuery(ctx context.Context, proof queryCacheLockFree, url string) error {
	resolver := &net.Resolver{}
	ips, err := resolver.LookupIP(ctx, "ip", url)
	if err != nil {
		return errors.Wrapf(err, "couldn't get IP for %q (DNS failure)", url)
	}
	if len(ips) == 0 {
		return errors.Errorf("Couldn't resolve %q to any address. Network down? (DNS failure)", url)
	}

	// We forward all IPs, which of these are usable is only known once we have a socket, see
	// [queryCache.socketedLockFree].
	results := sliceutils.Map(ips, func(ip net.IP) queryCacheItem {
		return queryCacheItem{addr: New(_UNRESOLVED, ip)}
	})
	q.setLockFree(proof, results)
	return nil
}

func (p *Ping) dnsRetry(
	ctx context.Context,
	url string,
	client chan<- PingResults,
	timestamp time.Time,
	rateLimit *time.Ticker,
	closer func(),
) (*addr, func()) {
	proof := p.addresses.Lock()
	defer p.addresses.Unlock(proof)
	// fast path, just get the ip from the cache if it exists
	if ip, ok := p.addresses.getLockFree(proof); ok {
		return ip, nil
	}

	var err error
	var newCloser func()
	slog.Debug("dns hard retry entry", "url", url, "cause", "p.addresses empty")
	// I know that a goto and label looks scary but I assure you dear reader that this is sane, since our
	// control flow and error handling path implies an infinite loop (Because we need to try listening for
	// packets forever unless cancelled by the parent). This infinite loop is coupled to the results of the
	// DNS query, therefore to truly retry against the network requires a loop around the two inner loops,
	// which if done with a `for` construct is much less legible.
HARD_RETRY:
	// Keeping doing a DNS query until we get a valid result, count each failure as a dropped packet
	for {
		// start again, do a new DNS query
		timeoutErr := pingTimeout{Duration: p.timeout}
		// FWIW I don't think this timeout actually makes a difference on most platforms, it seems like OS
		// controlled Dialer and Resolver Timeouts come into effect before this will. It may also be
		// https://github.com/golang/go/issues/36848
		dnsTimeout, cancel := context.WithTimeoutCause(ctx, timeoutErr.Duration, timeoutErr)
		defer cancel()
		err = p.addresses._DNSQuery(dnsTimeout, proof, url)
		if err != nil {
			client <- p.rate.addTo(packetLoss(nil, timestamp, DNSFailure))
			if rateLimit != nil {
				<-rateLimit.C
			}
			timestamp = time.Now()
			p.addresses.clearLockFree(proof)
		} else {
			break
		}

		// Now is also a sane point in the function to determine if the parent wants us to stop spinning our
		// hamster wheel trying to find a packet. We only check this so we gracefully exit instead of spamming
		// DNS queries as we die.
		err := ctx.Err()
		if err != nil {
			return nil, nil
		}
	}
	// Reset our listening, it's a chance our NIC died in which case we need to restart this. I don't
	// think we can tell that the inner listener died. Don't use exp back off here, this can only be a
	// client issue.
	closer()
	for {
		newCloser, err = p.startListening(url, p.addresses.ipsLockFree(proof))
		if err == nil {
			p.addresses.socketedLockFree(proof, p.addrType)
			break
		}
		// Now is a sane point in the function to determine if the parent wants us to stop spinning our
		// hamster wheel trying to find a packet. Overly checking this value is wasteful and unhelpful, we
		// expect the ratelimited loop to do that the majority of the time.
		if ctx.Err() != nil {
			return nil, nil
		}
		// Report the failure and respect the rate limit, otherwise a host which can never listen for these
		// addresses (e.g. IPv6 is disabled) would silently spin on DNS queries.
		result := packetLoss(nil, timestamp, DNSFailure)
		result.InternalErr = err
		client <- p.rate.addTo(result)
		if rateLimit != nil {
			<-rateLimit.C
		}
		timestamp = time.Now()
		goto HARD_RETRY
	}

	ip, ok := p.addresses.getLockFree(proof)
	if !ok {
		p.addresses.clearLockFree(proof)
		goto HARD_RETRY // Avoid recursion, if we made it here either we have a fresh restart the entire address pool is exhausted
	}
	slog.Debug("dns hard retry exit", "url", url, "ip", ip)
	return ip, newCloser
}
