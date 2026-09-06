package security

import "testing"

func TestSourcePolicyRejectsSpoofedLeftmostForwardedAddress(t *testing.T) {
	policy, err := NewSourcePolicy([]string{"10.0.0.0/8"}, []string{"127.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	source := policy.Resolve("127.0.0.1:8080", "10.1.2.3, 203.0.113.9")
	if source != "203.0.113.9" || policy.AllowsSetup(source) {
		t.Fatalf("spoofed chain resolved to %q, setup allowed = %v", source, policy.AllowsSetup(source))
	}
}

func TestSourcePolicyUsesForwardedClientOnlyFromTrustedProxy(t *testing.T) {
	policy, err := NewSourcePolicy([]string{"10.0.0.0/8"}, []string{"127.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	if source := policy.Resolve("192.0.2.4:8080", "10.1.2.3"); source != "192.0.2.4" {
		t.Fatalf("untrusted peer supplied source %q", source)
	}
	if source := policy.Resolve("127.0.0.1:8080", "10.1.2.3"); source != "10.1.2.3" || !policy.AllowsSetup(source) {
		t.Fatalf("trusted proxy source = %q, allowed = %v", source, policy.AllowsSetup(source))
	}
}
