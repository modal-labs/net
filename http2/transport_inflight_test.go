// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package http2

import "testing"

func TestConnInFlightAccounting(t *testing.T) {
	cc := &ClientConn{connInFlightCap: 100}

	if cc.connInFlightFullLocked() {
		t.Fatal("new conn reported full")
	}

	// Credit granted before anything was written (e.g. a large connection
	// window granted at setup) must not drive the counter negative.
	cc.connRefundLocked(1 << 20)
	if cc.connInFlight != 0 {
		t.Fatalf("connInFlight = %d after pre-grant refund, want 0", cc.connInFlight)
	}

	cc.connInFlight = 100
	if !cc.connInFlightFullLocked() {
		t.Fatal("conn at cap not reported full")
	}

	cc.connRefundLocked(30)
	if cc.connInFlight != 70 {
		t.Fatalf("connInFlight = %d, want 70", cc.connInFlight)
	}
	if cc.connInFlightFullLocked() {
		t.Fatal("conn below cap reported full")
	}

	// Over-refund (peer window updates exceeding our unacknowledged bytes)
	// clamps at zero rather than going negative.
	cc.connRefundLocked(1000)
	if cc.connInFlight != 0 {
		t.Fatalf("connInFlight = %d after over-refund, want 0", cc.connInFlight)
	}
}

func TestConnInFlightDisabled(t *testing.T) {
	cc := &ClientConn{} // cap unset: spec behavior

	cc.connInFlight = 1 << 30
	if cc.connInFlightFullLocked() {
		t.Fatal("uncapped conn reported full")
	}
	cc.connRefundLocked(5)
	if cc.connInFlight != 1<<30 {
		t.Fatal("refund accounting should be inert when cap is unset")
	}
}
