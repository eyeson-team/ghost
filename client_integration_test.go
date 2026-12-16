package ghost

import (
	"os"
	"testing"
	"time"

	"github.com/eyeson-team/eyeson-go"
)

// TestIntegrationMediaDirections joins a real eyeson room per case and checks
// that the call connects. It is skipped unless EYESON_API_KEY is set.
// EYESON_API_ENDPOINT overrides the default https://api.eyeson.team.
func TestIntegrationMediaDirections(t *testing.T) {
	apiKey := os.Getenv("EYESON_API_KEY")
	if apiKey == "" {
		t.Skip("EYESON_API_KEY not set")
	}
	endpoint := os.Getenv("EYESON_API_ENDPOINT")
	if endpoint == "" {
		endpoint = "https://api.eyeson.team"
	}

	cases := []struct {
		name      string
		opts      []ClientOption
		sendAudio bool
		sendVideo bool
	}{
		{"default", nil, true, true},
		{"audio-only", []ClientOption{WithVideo(MediaDisabled)}, true, false},
		{"video-only", []ClientOption{WithAudio(MediaDisabled)}, false, true},
		{"video-recvonly", []ClientOption{WithVideo(MediaRecvOnly)}, true, false},
		{"audio-sendonly", []ClientOption{WithAudio(MediaSendOnly)}, true, true},
		{"send-only", []ClientOption{WithSendOnly()}, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			api, err := eyeson.NewClient(apiKey, eyeson.WithCustomEndpoint(endpoint))
			if err != nil {
				t.Fatalf("eyeson.NewClient: %s", err)
			}
			// An empty room id creates a new room for this case.
			room, err := api.Rooms.Join("", "ghost-"+c.name, nil)
			if err != nil {
				t.Fatalf("join room: %s", err)
			}
			t.Cleanup(func() {
				if err := room.StopMeeting(); err != nil {
					t.Logf("stop meeting: %s", err)
				}
			})
			if err := room.WaitReady(); err != nil {
				t.Fatalf("wait for room: %s", err)
			}

			client, err := NewClient(room.Data, c.opts...)
			if err != nil {
				t.Fatalf("NewClient: %s", err)
			}
			t.Cleanup(client.Destroy)

			type writers struct{ video, audio RTPWriter }
			connected := make(chan writers, 1)
			client.SetConnectedHandler(func(ok bool, video, audio RTPWriter) {
				if ok {
					select {
					case connected <- writers{video, audio}:
					default:
					}
				}
			})

			if err := client.Call(); err != nil {
				t.Fatalf("Call: %s", err)
			}
			t.Cleanup(func() {
				if err := client.TerminateCall(); err != nil {
					t.Logf("TerminateCall: %s", err)
				}
			})

			select {
			case w := <-connected:
				if got := w.audio != nil; got != c.sendAudio {
					t.Errorf("audio writer present = %v, want %v", got, c.sendAudio)
				}
				if got := w.video != nil; got != c.sendVideo {
					t.Errorf("video writer present = %v, want %v", got, c.sendVideo)
				}
			case <-time.After(30 * time.Second):
				t.Fatal("not connected within 30s")
			}
		})
	}
}
