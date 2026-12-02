package weakset

import (
	"runtime"
	"testing"
)

func TestLiveSnapshotReleasesRetiredRegistrations(t *testing.T) {
	var s Set[[32]byte]
	var members [128]*[32]byte
	for i := range members {
		members[i] = new([32]byte)
		s.Add(members[i])
	}
	survivor := members[0]
	runtime.KeepAlive(members)
	clear(members[:])
	runtime.GC()
	live := s.Live()
	if len(live) != 1 || live[0] != survivor || len(s.members) != 1 || cap(s.members) >= len(members) {
		t.Fatalf("snapshot = %d members, registry length %d, capacity %d", len(live), len(s.members), cap(s.members))
	}
}

func TestStorageFollowsTheLiveSetRatherThanEveryMember(t *testing.T) {
	var s Set[[16]byte]
	for range 16 {
		for range 32 {
			s.Add(new([16]byte))
		}
		runtime.GC()
	}
	live := new([16]byte)
	s.Add(live)
	if len(s.members) > 64 || cap(s.members) > 128 {
		t.Fatalf("retained weak handles grew with registry age: len=%d cap=%d", len(s.members), cap(s.members))
	}
	runtime.KeepAlive(live)
}
