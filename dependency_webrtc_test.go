package main

import (
	"net"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

// Exercise the WebRTC DTLS/SCTP path with local peers only, without OpenAI
// credentials, public STUN servers or a production service.
func TestLocalWebRTCDataChannel(t *testing.T) {
	se := webrtc.SettingEngine{}
	se.SetIncludeLoopbackCandidate(true)
	se.SetIPFilter(func(ip net.IP) bool { return ip.IsLoopback() })
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	api := webrtc.NewAPI(webrtc.WithSettingEngine(se))
	offerer, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer offerer.Close()
	answerer, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer answerer.Close()

	received := make(chan string, 1)
	answerer.OnDataChannel(func(dc *webrtc.DataChannel) {
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			select {
			case received <- string(msg.Data):
			default:
			}
		})
	})
	dc, err := offerer.CreateDataChannel("dependency-smoke", nil)
	if err != nil {
		t.Fatal(err)
	}
	sent := make(chan error, 1)
	const payload = "local DTLS data channel smoke"
	dc.OnOpen(func() { sent <- dc.SendText(payload) })

	offer, err := offerer.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	offerGathered := webrtc.GatheringCompletePromise(offerer)
	if err = offerer.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}
	select {
	case <-offerGathered:
	case <-time.After(10 * time.Second):
		t.Fatal("offer ICE gathering timed out")
	}
	if err = answerer.SetRemoteDescription(*offerer.LocalDescription()); err != nil {
		t.Fatal(err)
	}

	answer, err := answerer.CreateAnswer(nil)
	if err != nil {
		t.Fatal(err)
	}
	answerGathered := webrtc.GatheringCompletePromise(answerer)
	if err = answerer.SetLocalDescription(answer); err != nil {
		t.Fatal(err)
	}
	select {
	case <-answerGathered:
	case <-time.After(10 * time.Second):
		t.Fatal("answer ICE gathering timed out")
	}
	if err = offerer.SetRemoteDescription(*answerer.LocalDescription()); err != nil {
		t.Fatal(err)
	}

	select {
	case err = <-sent:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("data channel did not open")
	}
	select {
	case msg := <-received:
		if msg != payload {
			t.Fatalf("received %q; want %q", msg, payload)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("local peer did not receive data")
	}
}
