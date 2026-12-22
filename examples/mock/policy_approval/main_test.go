package main

import "context"

func Example() {
	if err := run(context.Background()); err != nil {
		panic(err)
	}
	// Output:
	// === Demo 1: Destructive tool approved by operator ===
	//   [approver] approving purge_cache({"namespace":"staging"})
	//   [tool] purge_cache(staging) executed
	//   [policy] purge_cache allowed and completed
	// Agent: Purged cache namespace "staging".
	//
	// === Demo 2: Destructive tool denied by operator ===
	//   [approver] denying purge_cache({"namespace":"production"})
	//   [policy] purge_cache denied (agent: tool call denied)
	// Agent: Skipped purging "production" because the request was denied.
	//
	// === Demo 3: Ask without approver fails closed ===
	//   [policy] purge_cache denied (agent: tool call denied)
	// Agent: Skipped purging "production" because the request was denied.
}
