# Review workload and complexity

Start with correctness, safety, and the behavior reviewers can verify. Inspect
the diff and follow the relevant caller, data store or external service to the
effect of the change.

- Use the expected workload from project docs, deployment configuration,
  limits, or measurements. Name the source and relevant scale, such as batch
  size, concurrency, replica count, retries, or requests per operation.
  If the expected load is unknown, state a bounded assumption. Show when
  the risk appears and what changes at that load. Distinguish a count derived
  from source from a runtime measurement.
- Look for unused code, redundant work, near-duplicate logic, dependencies
  with a suitable existing replacement, and abstractions for hypothetical use.
  Name the exact code to remove or simplify and the existing helper, caller,
  or standard-library operation that can cover it. Explain why the smaller
  change preserves behavior, safeguards, and tests. Use a concrete maintenance
  cost or observable consequence to justify raising a finding.
- Report production and replay checks that are still open when they bear on
  readiness. Keep findings separate from hypothetical load and optional
  cleanup. Avoid estimates based solely on line count.
