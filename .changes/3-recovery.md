### Dashboard connection health

- Recent errors marks recovery only when the latest retained outcome for the same provider, connection and model is a later success. An indexed lookup keeps this separate from the 100-failure sample.
- See enabled connections with and without recorded errors and disabled connections. Confirm a manual connection test before contacting a provider; its result does not override model history.
- SQLite tests cover unrelated requests, later failures, missing identifiers, disabled connections and indexed lookups.
