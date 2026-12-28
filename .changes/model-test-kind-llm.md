---
bump: patch
---

fix(dashboard): accept the catalog's "llm"/"chat" kind in the model test probe

The per-model Test button and Check all models send ModelItem.kind, and
getModelKind falls back to "llm" (some rows say "chat"). The probe handler's
whitelist only knew "" as the chat default, so every plain LLM model was
refused with 400 "unsupported model kind: llm" before any probe ran.

isProbeKind now maps "llm" and "chat" onto the same chat lane the empty kind
already used (probePath/probeFor/dispatchProbe/verdictForKind all default to
Chat Completions). Red-first test pins the accepted vocabulary and still
refuses kinds with no probe lane (webSearch, webFetch).
