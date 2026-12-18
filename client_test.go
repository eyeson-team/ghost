package ghost

import (
	"reflect"
	"strings"
	"testing"

	"github.com/eyeson-team/gosepp/v3"
	"github.com/pion/webrtc/v3"
)

// testConfig is a ClientConfigInterface without ICE servers and with an
// unreachable signaling endpoint.
type testConfig struct{}

func (testConfig) GetSigEndpoint() string        { return "wss://127.0.0.1:1/unreachable" }
func (testConfig) GetAuthToken() string          { return "" }
func (testConfig) GetClientID() string           { return "client" }
func (testConfig) GetConfID() string             { return "conf" }
func (testConfig) GetStunServers() []string      { return nil }
func (testConfig) GetTurnServerURLs() []string   { return nil }
func (testConfig) GetTurnServerPassword() string { return "" }
func (testConfig) GetTurnServerUsername() string { return "" }
func (testConfig) GetDisplayname() string        { return "ghost" }

// newTestClient applies opts and sets up the peer connection, without
// signaling.
func newTestClient(t *testing.T, opts ...ClientOption) *Client {
	t.Helper()
	cl := &Client{
		callInfo:   testConfig{},
		logger:     &StdoutLogger{},
		videoCodec: webrtc.MimeTypeVP8,
	}
	for _, opt := range opts {
		opt(cl)
	}
	if err := cl.initStack(cl.videoCodec); err != nil {
		t.Fatalf("initStack: %s", err)
	}
	t.Cleanup(func() { cl.peerConnection.Close() })
	return cl
}

// mediaSections returns "kind direction" for every audio and video section
// of the sdp.
func mediaSections(sdp string) []string {
	sections := []string{}
	for _, line := range strings.Split(sdp, "\r\n") {
		if strings.HasPrefix(line, "m=") {
			kind := strings.SplitN(line[2:], " ", 2)[0]
			sections = append(sections, kind)
			continue
		}
		switch line {
		case "a=sendrecv", "a=sendonly", "a=recvonly", "a=inactive":
			if n := len(sections); n > 0 {
				sections[n-1] += " " + line[2:]
			}
		}
	}
	media := []string{}
	for _, s := range sections {
		if !strings.HasPrefix(s, "application") {
			media = append(media, s)
		}
	}
	return media
}

func offerSections(t *testing.T, cl *Client) []string {
	t.Helper()
	offer, err := cl.peerConnection.CreateOffer(nil)
	if err != nil {
		t.Fatalf("CreateOffer: %s", err)
	}
	return mediaSections(offer.SDP)
}

// TestMediaDefault tests that default options offer video and audio sendrecv.
func TestMediaDefault(t *testing.T) {
	cl := newTestClient(t)
	want := []string{"video sendrecv", "audio sendrecv"}
	if got := offerSections(t, cl); !reflect.DeepEqual(got, want) {
		t.Errorf("sections = %q, want %q", got, want)
	}
}

// TestMediaDirections tests the offered sections and local tracks per
// direction, for each kind with the other kind sendrecv.
func TestMediaDirections(t *testing.T) {
	cases := []struct {
		direction MediaDirection
		section   string // "" means no section
		hasTrack  bool
	}{
		{MediaSendRecv, "sendrecv", true},
		{MediaSendOnly, "sendonly", true},
		{MediaRecvOnly, "recvonly", false},
		{MediaDisabled, "", false},
	}
	for _, c := range cases {
		cl := newTestClient(t, WithAudio(c.direction))
		want := []string{"video sendrecv"}
		if c.section != "" {
			want = append(want, "audio "+c.section)
		}
		if got := offerSections(t, cl); !reflect.DeepEqual(got, want) {
			t.Errorf("audio %v: sections = %q, want %q", c.direction, got, want)
		}
		if got := cl.audioTrack != nil; got != c.hasTrack {
			t.Errorf("audio %v: has track = %v, want %v", c.direction, got, c.hasTrack)
		}
		if cl.videoTrack == nil {
			t.Errorf("audio %v: video track missing", c.direction)
		}

		cl = newTestClient(t, WithVideo(c.direction))
		want = []string{}
		if c.section != "" {
			want = append(want, "video "+c.section)
		}
		want = append(want, "audio sendrecv")
		if got := offerSections(t, cl); !reflect.DeepEqual(got, want) {
			t.Errorf("video %v: sections = %q, want %q", c.direction, got, want)
		}
		if got := cl.videoTrack != nil; got != c.hasTrack {
			t.Errorf("video %v: has track = %v, want %v", c.direction, got, c.hasTrack)
		}
		if cl.audioTrack == nil {
			t.Errorf("video %v: audio track missing", c.direction)
		}
	}
}

// TestMediaAudioOnly tests that an audio-only client offers only audio.
func TestMediaAudioOnly(t *testing.T) {
	cl := newTestClient(t, WithVideo(MediaDisabled))
	want := []string{"audio sendrecv"}
	if got := offerSections(t, cl); !reflect.DeepEqual(got, want) {
		t.Errorf("sections = %q, want %q", got, want)
	}
}

// TestMediaVideoOnly tests that a video-only client offers only video.
func TestMediaVideoOnly(t *testing.T) {
	cl := newTestClient(t, WithAudio(MediaDisabled))
	want := []string{"video sendrecv"}
	if got := offerSections(t, cl); !reflect.DeepEqual(got, want) {
		t.Errorf("sections = %q, want %q", got, want)
	}
}

// TestAsRTPWriter tests that a missing track becomes an untyped nil
// RTPWriter, so callers can compare it with nil.
func TestAsRTPWriter(t *testing.T) {
	if w := asRTPWriter(nil); w != nil {
		t.Errorf("asRTPWriter(nil) = %#v, want nil", w)
	}
	track, err := webrtc.NewTrackLocalStaticRTP(
		webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus}, "audio", "pion")
	if err != nil {
		t.Fatal(err)
	}
	if w := asRTPWriter(track); w == nil {
		t.Error("asRTPWriter(track) = nil, want track")
	}
}

// TestNewClientNoMedia tests that NewClient fails before signaling when audio
// and video are both disabled.
func TestNewClientNoMedia(t *testing.T) {
	cl, err := NewClient(testConfig{}, WithAudio(MediaDisabled), WithVideo(MediaDisabled))
	if err == nil {
		cl.Destroy()
		t.Fatal("NewClient: got nil error")
	}
	if !strings.Contains(err.Error(), "no media") {
		t.Errorf("NewClient: error = %q, want the no-media error", err)
	}
}

// TestWithSendOnly tests that WithSendOnly offers both kinds sendonly, and
// that a later WithVideo overrides it.
func TestWithSendOnly(t *testing.T) {
	cl := newTestClient(t, WithSendOnly())
	want := []string{"video sendonly", "audio sendonly"}
	if got := offerSections(t, cl); !reflect.DeepEqual(got, want) {
		t.Errorf("sections = %q, want %q", got, want)
	}

	cl = newTestClient(t, WithSendOnly(), WithVideo(MediaRecvOnly))
	want = []string{"video recvonly", "audio sendonly"}
	if got := offerSections(t, cl); !reflect.DeepEqual(got, want) {
		t.Errorf("with WithVideo(MediaRecvOnly): sections = %q, want %q", got, want)
	}
}

var _ EyesonClient = (*Client)(nil)

// TestMemberlistHandler tests that memberlist updates reach the handler
// unchanged, and that no handler is a no-op.
func TestMemberlistHandler(t *testing.T) {
	platform := "web"
	update := gosepp.MsgMemberlistData{
		CallID: "call",
		Count:  2,
		Add:    []gosepp.Member{{ClientID: "b", Platform: &platform}},
		Del:    []string{"c"},
		Media:  []gosepp.Media{{MediaID: "m", PlayID: "p"}},
	}

	cl := &Client{}
	cl.onMemberlist(update)

	var got []gosepp.MsgMemberlistData
	cl.SetMemberlistHandler(func(u gosepp.MsgMemberlistData) { got = append(got, u) })
	cl.onMemberlist(update)
	want := []gosepp.MsgMemberlistData{update}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("handler got %+v, want %+v", got, want)
	}
}

// TestSourceUpdateHandler tests that source updates reach the handler
// unchanged, and that no handler is a no-op.
func TestSourceUpdateHandler(t *testing.T) {
	presenter := 1
	update := gosepp.MsgSourceUpdateData{
		CallID:       "call",
		AudioSources: []int{0, 1},
		VideoSources: []int{1},
		Layout:       1,
		Sources:      []string{"a", "b"},
		PresenterSrc: &presenter,
	}

	cl := &Client{}
	cl.onSourceUpdate(update)

	var got []gosepp.MsgSourceUpdateData
	cl.SetSourceUpdateHandler(func(u gosepp.MsgSourceUpdateData) { got = append(got, u) })
	cl.onSourceUpdate(update)
	want := []gosepp.MsgSourceUpdateData{update}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("handler got %+v, want %+v", got, want)
	}
}
