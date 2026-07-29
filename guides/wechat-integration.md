# WeChat integration guide

## Safety boundaries

- Keep Shadowrocket running and preserve its node, rules, DNS, MITM, scripts,
  modules, certificates, and tunnel state unless the user explicitly expands
  scope.
- Do not edit or copy WeChat account-state directories, MMKV data, preferences,
  cookies, tokens, or private proxy databases.
- Do not automate WeChat with fixed coordinates, OCR clicks, keyboard tab
  counts, or guessed menu positions.
- Reuse only capability-based automation: bundle-ID discovery, bounded waits,
  semantic targets, single-flight state, and verified postconditions.

## Evidence model

Separate failures into application discovery, process discovery, window/page
state, proxy ingress, target request, HTML injection, frontend connection, and
click/download stages. Never call a simulated button or static screenshot a
real WeChat validation.

A proxy connection is ready only when at least one fresh signal is observed:

- a target WeChat request or HTML-injection counter increases after the current
  check baseline; or
- the injected video-channel or official-account frontend connects.

Opening WeChat, writing a system proxy, or observing unrelated proxy traffic is
not success.

## Collaboration

When the user requests the established dual-agent workflow, use the signed-in
ChatGPT Web session with GPT-5.6 Sol and High intelligence for an independent
engineering review. Provide verified local evidence and the exact allowed
scope. Codex remains responsible for source inspection, implementation,
correction, tests, and final acceptance.

If ChatGPT Web takes time, wait in longer intervals. Continue immediately once
the result is available. Ask the user only for login, verification, or an
unavoidable real-app interaction.
