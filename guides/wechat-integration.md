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
- A semantic label may be used to obtain the control's current accessibility
  position and size. Re-read the geometry, verify the hit target where macOS
  exposes one, issue exactly one physical click, and confirm the expected page
  transition. Do not combine `AXPress` with a physical click. On an
  exact tested WeChat build, a system-wide hit result that is exactly the full
  active display may be treated as non-informative; no other ambiguous group
  or overlay is allowed. Do not treat a successful accessibility action return
  value as proof that WeChat changed state.

## Proxy configuration automation

- Enable automation only for an exact verified WeChat bundle ID, version, and
  build. Match complete English accessibility labels and the full login/proxy
  page signatures; ambiguity or any unexpected editable field must fail closed.
- The action must be explicitly initiated from the local same-origin Workbench.
  Derive `127.0.0.1` and the listener port from the running backend; never
  accept proxy values, credentials, or account data from the browser request.
- Never read, fill, or overwrite proxy credentials. If an active different
  proxy or credential field is present, stop and retain the manual fallback.
- For credential fields, inspect only whether the native string is empty; do
  not convert the account or password value into a Go string. If enabling the
  proxy checkbox reveals a stored address or port, compare it again before
  writing anything and restore the checkbox if it conflicts.
- Read back the checkbox, address, and port before Save. Confirm Save only when
  the verified proxy page returns to the verified login page. Then locate the
  one exact `Enter Weixin` button again, click its current verified geometry,
  and require both the button to disappear and the main window to expand
  relative to the login window.
- If the verified main window is already open, a normal check must not restart
  WeChat. Offer a separate repair action only after the user confirms that a
  real target page cannot connect. That explicit repair may request a graceful
  WeChat termination, wait for complete exit without forcing the process,
  relaunch, and repeat configuration once before entering. Never infer that a
  restart is needed merely because the user has not opened a target
  video-channel or official-account page.
- Consume that repair authorization when the request starts. A failed request or
  ordinary retry must not inherit it; only a newly observed `already_entered`
  state may offer another explicit repair.
- A verified WeChat process may outlive its last window. Before inspecting the
  page, open the explicit verified installation to restore a missing window and
  activate the one verified running instance.
- Treat every attempted native field write as potentially mutating. If its
  accessibility readback fails or differs, restore the original field values
  and checkbox state; report rollback failure unless every restoration is
  confirmed.
- Before every status or automation action, verify the running application's
  actual bundle path, bundle identifier, short version, and build against the
  approved baseline. Do not infer the running copy from a fixed plist path.
- Do not require the relaunched process to have a numerically different PID:
  macOS may reuse it. Require an observed zero-process interval, relaunch, and
  fresh accessibility application/window/control objects and traffic baseline.
- A saved setting and a verified main window are still not proof that target
  traffic reached the downloader.
- Keep the macOS automation bridge compatible with the release build's
  `CGO_ENABLED=0` baseline. Use the native accessibility and event APIs through
  the existing pure-Go bridge rather than introducing a cgo-only release path.

## Evidence model

Separate failures into application discovery, process discovery, window/page
state, proxy ingress, target request, HTML injection, frontend connection, and
click/download stages. Never call a simulated button or static screenshot a
real WeChat validation.

A proxy connection is ready only when at least one fresh signal is observed:

- a target WeChat request or HTML-injection counter increases after the current
  check baseline; or
- the injected video-channel or official-account frontend connects.

After saving or repairing the proxy, discard the earlier observation baseline.
An already-connected frontend is not new evidence; require a false-to-true
frontend transition or increased target request/injection counters after the
post-configuration baseline. While configuration is running, polling may
update endpoint metadata but must not mark the operation ready or replace a
configuration error.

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
