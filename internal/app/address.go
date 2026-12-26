// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"log"
	"net"
	"slices"
	"time"

	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

const lookUpWithin = 3 * time.Second

// useGame makes the client for an address. What the one before it still reports is ignored.
func (a *App) useGame(addr string) {
	a.handler = &gameHandler{App: a, addr: addr}
	a.client = pureplay.NewClient(addr, a.opts.Version, a.cfg.TokenFor(addr), a.handler)
}

// runGame keeps a connection to the chosen address, until ctx is done.
func (a *App) runGame(ctx context.Context) {
	for ctx.Err() == nil {
		a.mu.Lock()
		client := a.client
		a.mu.Unlock()
		clientCtx, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { client.Run(clientCtx); close(done) }()
		a.waitForNewGame(ctx, client)
		stop()
		<-done
	}
}

// waitForNewGame returns when the app uses another client than this one, or ctx is done.
func (a *App) waitForNewGame(ctx context.Context, client *pureplay.Client) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.gameChanged:
		}
		a.mu.Lock()
		changed := a.client != client
		a.mu.Unlock()
		if changed {
			return
		}
	}
}

// setPureplay takes the address as the name.
func (a *App) setPureplay(x *action) error {
	if a.opts.PureplayAddr != "" {
		return errors.New("the address was set when SimCaddie was started")
	}
	addr, err := pureplay.Address(x.Name)
	if err != nil {
		return err
	}
	if addr == a.handler.addr {
		return nil
	}
	a.cfg.Pureplay = addr
	if addr == pureplay.DefaultAddr {
		a.cfg.Pureplay = ""
	}
	a.save()
	a.game = game{link: linkSearching}
	a.linkLost()
	a.useGame(addr)
	poke(a.gameChanged)
	log.Printf("pureplay: now at %s", addr)
	return nil
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// onThisComputer is whether an address is one of this computer's own. It can be slow, so call it
// without holding the lock.
func onThisComputer(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if isLoopback(host) {
		return true
	}
	own, err := net.InterfaceAddrs()
	if err != nil {
		log.Printf("this computer's addresses: %v", err)
		return false
	}
	ctx, stop := context.WithTimeout(context.Background(), lookUpWithin)
	defer stop()
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	if err != nil {
		log.Printf("pureplay: %v", err)
		return false
	}
	return len(ips) > 0 && !slices.ContainsFunc(ips, func(ip net.IP) bool {
		return !ip.IsLoopback() && !slices.ContainsFunc(own, func(o net.Addr) bool {
			n, ok := o.(*net.IPNet)
			return ok && n.IP.Equal(ip)
		})
	})
}
