package ghost

import (
	"os"
	"testing"
	"time"

	"github.com/eyeson-team/eyeson-go"
	"github.com/eyeson-team/gosepp/v3"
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

// TestIntegrationMemberlist joins clients A and B to one room and checks that
// A sees B join and leave, and gets a source update. It is skipped unless
// EYESON_API_KEY is set.
func TestIntegrationMemberlist(t *testing.T) {
	apiKey := os.Getenv("EYESON_API_KEY")
	if apiKey == "" {
		t.Skip("EYESON_API_KEY not set")
	}
	endpoint := os.Getenv("EYESON_API_ENDPOINT")
	if endpoint == "" {
		endpoint = "https://api.eyeson.team"
	}
	api, err := eyeson.NewClient(apiKey, eyeson.WithCustomEndpoint(endpoint))
	if err != nil {
		t.Fatalf("eyeson.NewClient: %s", err)
	}

	roomA, err := api.Rooms.Join("", "ghost-memberlist-a", nil)
	if err != nil {
		t.Fatalf("join room A: %s", err)
	}
	t.Cleanup(func() {
		if err := roomA.StopMeeting(); err != nil {
			t.Logf("stop meeting: %s", err)
		}
	})
	if err := roomA.WaitReady(); err != nil {
		t.Fatalf("wait for room: %s", err)
	}

	members := make(chan gosepp.MsgMemberlistData, 64)
	sources := make(chan gosepp.MsgSourceUpdateData, 64)
	clientA := callAndWait(t, roomA.Data, func(c EyesonClient) {
		c.SetMemberlistHandler(func(u gosepp.MsgMemberlistData) {
			select {
			case members <- u:
			default:
			}
		})
		c.SetSourceUpdateHandler(func(u gosepp.MsgSourceUpdateData) {
			select {
			case sources <- u:
			default:
			}
		})
	})
	t.Cleanup(func() { clientA.TerminateCall() })

	roomB, err := api.Rooms.Join(roomA.Data.Room.ID, "ghost-memberlist-b", nil)
	if err != nil {
		t.Fatalf("join room B: %s", err)
	}
	if err := roomB.WaitReady(); err != nil {
		t.Fatalf("wait for room B: %s", err)
	}
	clientB := callAndWait(t, roomB.Data, nil)
	idB := roomB.Data.GetClientID()

	waitMemberlist(t, members, "add "+idB, func(u gosepp.MsgMemberlistData) bool {
		for _, m := range u.Add {
			if m.ClientID == idB {
				return true
			}
		}
		return false
	})

	if err := clientB.TerminateCall(); err != nil {
		t.Fatalf("TerminateCall B: %s", err)
	}
	waitMemberlist(t, members, "del "+idB, func(u gosepp.MsgMemberlistData) bool {
		for _, id := range u.Del {
			if id == idB {
				return true
			}
		}
		return false
	})

	select {
	case <-sources:
	case <-time.After(30 * time.Second):
		t.Fatal("no source update within 30s")
	}
}

// callAndWait creates a client for room, applies setup, calls and waits until
// it is connected.
func callAndWait(t *testing.T, room *eyeson.RoomResponse, setup func(EyesonClient)) EyesonClient {
	t.Helper()
	client, err := NewClient(room)
	if err != nil {
		t.Fatalf("NewClient: %s", err)
	}
	t.Cleanup(client.Destroy)
	if setup != nil {
		setup(client)
	}
	connected := make(chan struct{}, 1)
	client.SetConnectedHandler(func(ok bool, _, _ RTPWriter) {
		if ok {
			select {
			case connected <- struct{}{}:
			default:
			}
		}
	})
	if err := client.Call(); err != nil {
		t.Fatalf("Call: %s", err)
	}
	select {
	case <-connected:
	case <-time.After(30 * time.Second):
		t.Fatal("not connected within 30s")
	}
	return client
}

// waitMemberlist reads updates until match is true, and fails after 30s.
func waitMemberlist(t *testing.T, updates <-chan gosepp.MsgMemberlistData, what string,
	match func(gosepp.MsgMemberlistData) bool) {
	t.Helper()
	timeout := time.After(30 * time.Second)
	for {
		select {
		case u := <-updates:
			t.Logf("memberlist: %+v", u)
			if match(u) {
				return
			}
		case <-timeout:
			t.Fatalf("no memberlist update with %s within 30s", what)
		}
	}
}
