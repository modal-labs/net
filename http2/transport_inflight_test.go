// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package http2

import (
	"context"
	"io"
	"net/http"
	"testing"
)

func TestConnInFlightPingBarrier(t *testing.T) {
	synctestTest(t, testConnInFlightPingBarrier)
}

func testConnInFlightPingBarrier(t testing.TB) {
	const cap = 32
	tc := newTestClientConn(t, func(tr *Transport) {
		tr.MaxConnInFlightBytes = cap
	})
	tc.greet()

	body := tc.newRequestBody()
	body.writeBytes(cap / 2)
	req := must(http.NewRequest("PUT", "https://dummy.tld/", body))
	rt := tc.roundTrip(req)
	tc.wantFrameType(FrameHeaders)
	tc.wantData(wantData{
		streamID: rt.streamID(),
		size:     cap / 2,
		multiple: true,
	})

	// Crossing half the cap records a logical barrier without sending a PING.
	tc.wantIdle()

	// The next ordinary PING carries the pending barrier.
	pingDone := make(chan error, 1)
	go func() {
		pingDone <- tc.cc.Ping(context.Background())
	}()
	ping := readFrame[*PingFrame](t, tc)
	tc.writePing(true, ping.Data)
	if err := <-pingDone; err != nil {
		t.Fatalf("Ping: %v", err)
	}

	// On reaching the hard cap, DATA pauses and an immediate PING is sent.
	body.writeBytes(cap + 1)
	tc.wantData(wantData{
		streamID: rt.streamID(),
		size:     cap,
		multiple: true,
	})
	barrier := readFrame[*PingFrame](t, tc)

	// The barrier pauses DATA, not new request HEADERS.
	req2 := must(http.NewRequest("GET", "https://dummy.tld/latency-sensitive", nil))
	rt2 := tc.roundTrip(req2)
	tc.wantFrameType(FrameHeaders)
	tc.writeHeaders(HeadersFrameParam{
		StreamID:   rt2.streamID(),
		EndHeaders: true,
		EndStream:  true,
		BlockFragment: tc.makeHeaderBlockFragment(
			":status", "204",
		),
	})
	rt2.wantStatus(204)

	// WINDOW_UPDATE is flow-control credit, not barrier acknowledgement.
	tc.writeWindowUpdate(0, 1)
	tc.wantIdle()

	tc.writePing(true, barrier.Data)
	tc.wantData(wantData{
		streamID: rt.streamID(),
		size:     1,
		multiple: true,
	})

	body.closeWithError(io.EOF)
	tc.wantData(wantData{
		streamID:  rt.streamID(),
		endStream: true,
	})
	tc.writeHeaders(HeadersFrameParam{
		StreamID:   rt.streamID(),
		EndHeaders: true,
		EndStream:  true,
		BlockFragment: tc.makeHeaderBlockFragment(
			":status", "200",
		),
	})
	rt.wantStatus(200)
}
