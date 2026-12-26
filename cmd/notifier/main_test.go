package main

import (
	"testing"
	"time"
)

func TestCPUIdleAndMissingSamples(t *testing.T) {
	prev := times("cpu 90 5 5 200 0 0 0 0 3 2")
	if prev.total != 300 || percent(prev, times("cpu 190 5 5 200 0 0 0 0 0 0")) != 100 || percent(prev, prev) >= 0 || percent(prev, times("cpu bad")) >= 0 {
		t.Fatal("bad CPU")
	}
	if percent(cpuTime{}, prev) >= 0 {
		t.Fatal("initial CPU value")
	}
}
func TestMonthlyMeterStaleAndOverflow(t *testing.T) {
	now := time.Unix(1791290101, 0).UTC()
	prefix := "M1 20261006 1791290100 1791289000 uuid 3 0\nWAN 10 5 300 200 "
	if n := monthly(prefix+"12300 45600\n", now); n != 57900 {
		t.Fatal("invalid usage", n)
	}
	if monthly(prefix+"12300 45600\n", now.Add(time.Hour)) != 0 || monthly(prefix+"18446744073709551615 1\n", now) != 0 {
		t.Fatal("stale or overflowing usage")
	}
}
