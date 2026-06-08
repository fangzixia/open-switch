package config

import "testing"

func TestSIPBindAddr(t *testing.T) {
	host, port, err := (SIPConfig{Listen: ":5060"}).BindAddr()
	if err != nil {
		t.Fatal(err)
	}
	if host != "0.0.0.0" || port != 5060 {
		t.Fatalf("got %s:%d", host, port)
	}

	host, port, err = (SIPConfig{Listen: "127.0.0.1:15060"}).BindAddr()
	if err != nil {
		t.Fatal(err)
	}
	if host != "127.0.0.1" || port != 15060 {
		t.Fatalf("got %s:%d", host, port)
	}
}

func TestMediaSRTPLevel(t *testing.T) {
	if (SIPConfig{SRTPMode: "sdes"}).MediaSRTPLevel() != 1 {
		t.Fatal("sdes")
	}
	if (SIPConfig{SRTPMode: "dtls"}).MediaSRTPLevel() != 2 {
		t.Fatal("dtls")
	}
}
