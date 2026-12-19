package queuego

import (
	"slices"
	"testing"
)

func TestShares(t *testing.T) {
	tests := []struct {
		name    string
		balance Balance
		maxJobs int
		minJobs int
		pending []int64
		unknown bool
		want    []int
	}{
		{name: "simple splits evenly, earlier queues get the remainder", balance: BalanceSimple, maxJobs: 10, minJobs: 1, pending: []int64{5, 0, 9}, want: []int{4, 3, 3}},
		{name: "simple with one job each", balance: BalanceSimple, maxJobs: 2, minJobs: 1, pending: []int64{3, 3}, want: []int{1, 1}},
		{name: "auto follows pending", balance: BalanceAuto, maxJobs: 10, minJobs: 1, pending: []int64{90, 10}, want: []int{9, 1}},
		{name: "auto gives an idle queue its minimum only", balance: BalanceAuto, maxJobs: 10, minJobs: 1, pending: []int64{0, 5}, want: []int{1, 9}},
		{name: "auto with a minimum per queue", balance: BalanceAuto, maxJobs: 10, minJobs: 2, pending: []int64{1, 1, 1}, want: []int{4, 3, 3}},
		{name: "auto with nothing pending falls back to simple", balance: BalanceAuto, maxJobs: 10, minJobs: 1, pending: []int64{0, 0}, want: []int{5, 5}},
		{name: "auto with unknown sizes falls back to simple", balance: BalanceAuto, maxJobs: 10, minJobs: 1, pending: []int64{90, 10}, unknown: true, want: []int{5, 5}},
		{name: "auto with no spare slots keeps the minimums", balance: BalanceAuto, maxJobs: 3, minJobs: 1, pending: []int64{1000, 1, 1}, want: []int{1, 1, 1}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := shares(tc.balance, tc.maxJobs, tc.minJobs, tc.pending, !tc.unknown)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("shares() = %v, want %v", got, tc.want)
			}
			if sum := sumInts(got); sum != tc.maxJobs {
				t.Fatalf("shares() sums to %d, want %d", sum, tc.maxJobs)
			}
		})
	}
}

func sumInts(values []int) int {
	total := 0
	for _, v := range values {
		total += v
	}
	return total
}
