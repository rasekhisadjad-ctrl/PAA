package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSpeechSetupHeartbeat(t *testing.T) {
	events := make(chan speechProgress, 8)
	ctx, send, stop := speechStreamHeartbeat(context.Background(), time.Millisecond, func(p speechProgress) error {
		select {
		case events <- p:
		default:
		}
		return nil
	})
	defer stop()
	select {
	case p := <-events:
		if p.Stage != "heartbeat" || p.Bytes != 0 {
			t.Fatalf("unexpected heartbeat: %+v", p)
		}
	case <-time.After(time.Second):
		t.Fatal("no progress message during upstream wait")
	}
	if err := send(speechProgress{Stage: "ready", Bytes: 5, Total: 5}); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("heartbeat continued past terminal event")
	}
}

func TestDailyExportDates(t *testing.T) {
	m := meetingRoom{
		Title: "دیلی • گزارش دیروز",
		Scope: "daily",
		Day:   "2026-12-26",
		meetingLive: meetingLive{
			Started: "2026-12-26T21:15:00Z",
		},
	}
	for _, tc := range []struct {
		en                bool
		current, reviewed string
	}{
		{false, "یکشنبه 2026-12-27", "شنبه 2026-12-26"},
		{true, "Sunday 2026-12-27", "Saturday 2026-12-26"},
	} {
		got := meetingTranscript(&m, tc.en)
		if !strings.Contains(got.Title, tc.current) || !strings.Contains(got.Text, tc.current) || !strings.Contains(got.Text, tc.reviewed) {
			t.Fatalf("wrong meeting or reviewed date: %+v", got)
		}
	}
}
