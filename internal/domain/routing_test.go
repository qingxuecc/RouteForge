package domain

import "testing"

func TestWANGroupBucketsCoverHundredAndHonorHealth(t *testing.T) {
	group := WANGroup{Mode: WANGroupWeighted, Members: []WANGroupMember{{UplinkID: "slow", Weight: 1}, {UplinkID: "fast", Weight: 3}}}
	buckets := WANGroupBuckets(group, nil)
	if len(buckets) != 2 || buckets[0].Start != 0 || buckets[len(buckets)-1].End != 99 {
		t.Fatalf("buckets=%#v", buckets)
	}
	onlySlow := WANGroupBuckets(group, map[string]bool{"slow": true})
	if len(onlySlow) != 1 || onlySlow[0].UplinkID != "slow" || onlySlow[0].End != 99 {
		t.Fatalf("healthy buckets=%#v", onlySlow)
	}
}

func TestFailoverBucketsSelectLowestHealthyPriority(t *testing.T) {
	group := WANGroup{Mode: WANGroupFailover, Members: []WANGroupMember{{UplinkID: "backup", Priority: 20, Weight: 1}, {UplinkID: "primary", Priority: 10, Weight: 1}}}
	buckets := WANGroupBuckets(group, map[string]bool{"backup": true, "primary": false})
	if len(buckets) != 1 || buckets[0].UplinkID != "backup" {
		t.Fatalf("buckets=%#v", buckets)
	}
}
