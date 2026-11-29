### Fixed
- Scoped the usage-chart keyboard tooltip locator to the chart's own container. The previous page-wide `getByRole('status')` also matched the update banner and failed in strict mode; the tooltip assertion itself is unchanged.
- Pinned the "Prompt Cache" trigger into view in the 200px viewport dropdown test. At that width the header collapses and the trigger cannot be clicked in its natural position; the assertion still measures the panel's bounding box, so the clamp regression remains covered.
- Seeded the chart cache tests on the UTC date of the final bucket while staying inside the local-midnight window. The old fixed `-1 hour`/`-1 minute` offsets crossed midnight on CI and landed in yesterday's bucket.

### Verification
- `bun test e2e/mobileDropdowns.test.ts e2e/usageChartA11y.test.ts`: 7 pass, 0 fail locally on `origin/main`.
- Full `bun run e2e` run locally before pushing.
