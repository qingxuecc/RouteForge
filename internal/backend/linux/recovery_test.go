package linux

import (
	"context"
	"testing"
)

func TestBuildForRestoreDoesNotRequireDiscoveryOrDesiredConfig(t *testing.T) {
	factory := NewParticipantFactory(runnerStub{}, nil, Paths{})
	participants, err := factory.BuildForRestore(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"networkmanager", "sysctl", "nftables", "dnsmasq"}
	if len(participants) != len(want) {
		t.Fatalf("got %d participants", len(participants))
	}
	for i, participant := range participants {
		if participant.Name() != want[i] {
			t.Fatalf("participant %d = %s", i, participant.Name())
		}
	}
}
