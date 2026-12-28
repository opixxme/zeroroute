### Dashboard

- Filter Recent errors by the last 15 minutes, hour, 6 hours or 24 hours. Counts use up to 100 failures within the selected period. Traffic and daily totals stay unchanged.
- See suggested actions for HTTP failures alongside the provider and log links.
- Tested time boundaries and grouped counts with SQLite fixtures and checked guidance for common and unknown status codes.

### Linux

- Build the Linux amd64 release with GOAMD64=v1 and no cgo to improve compatibility with older CPUs.
