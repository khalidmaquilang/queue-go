package queuego

// shares splits a supervisor's job slots between its queues. The result has one
// entry per queue and always sums to maxJobs.
func shares(balance Balance, maxJobs, minJobs int, pending []int64, known bool) []int {
	queues := len(pending)
	var total int64
	for _, p := range pending {
		total += p
	}
	if balance != BalanceAuto || !known || total == 0 {
		return evenShares(maxJobs, queues)
	}

	out := make([]int, queues)
	rest := maxJobs - minJobs*queues
	given := 0
	for i, p := range pending {
		out[i] = minJobs + int(int64(rest)*p/total)
		given += out[i] - minJobs
	}
	for i := 0; given < rest; i++ {
		out[i%queues]++
		given++
	}
	return out
}

func evenShares(maxJobs, queues int) []int {
	out := make([]int, queues)
	for i := range out {
		out[i] = maxJobs / queues
		if i < maxJobs%queues {
			out[i]++
		}
	}
	return out
}
