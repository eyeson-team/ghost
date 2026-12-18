
# eyeson Ghost - Go Host Streaming Client

A [pion](https://github.com/pion/webrtc) based eyeson client written in Go.
Build cross-plattform video applications that connect to any eyeson video
conference.

![](./ghost.png)

Create a [community eyeson API key](https://developers.eyeson.team) to get started,
visit the [documentation](https://eyeson-team.github.io/api/) or [eyeson-go
package](https://pkg.go.dev/github.com/eyeson-team/eyeson-go)

## Usage

Visit [examples](examples/) to find ready-to-use cli apps for streaming with
RTMP or local video files.

Please note that you're required to keep the meeting busy as if no participants
are connected it will shutdown after a short period of time. A common way to do
so is to join with a participant using the web interface and mute your audio
and video.

## Media Direction

Audio and video are sent and received by default. Change this per kind with
`WithAudio` and `WithVideo`:

```go
// audio only
client, err := ghost.NewClient(cfg, ghost.WithVideo(ghost.MediaDisabled))
```

## Memberlist and Layout Updates

Set handlers before `Call()` to follow who is in the meeting and how the
podium is laid out:

```go
client.SetMemberlistHandler(func(u gosepp.MsgMemberlistData) {
	// u.Add, u.Del and u.Count describe the change since the last update
})
client.SetSourceUpdateHandler(func(u gosepp.MsgSourceUpdateData) {
	// u.Layout, u.Sources, u.VideoSources, ...
})
```

- Memberlist updates are deltas. Keep your own list if you need the full set.
- Memberlist updates sent before the call is accepted are not delivered.
- Handlers run on the signaling goroutine, so return quickly.
- With `WithNoConfProtocol()` the server sends neither update.

## Reader Interface

The rtp-packet stream is made available on the interface.

## Development

```sh
$ make test # run the testsuite
```
