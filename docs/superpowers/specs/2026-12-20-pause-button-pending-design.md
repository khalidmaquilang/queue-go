# Pause button stays blocked until the worker confirms

Status: approved 2026-12-20. Size: small change.

## Why

Pause and Continue only store a signal, so the request returns at once and the
button unlocks. The worker reads signals every 2s and the dashboard polls every
3s, so for up to about 5s a clickable "Pause" looks as if it did nothing.

## Goals

- A supervisor's button is blocked, reading "Pausing…" or "Continuing…", while
  the requested state differs from the state its worker reports.
- It stays blocked until the refresh that follows the click has finished, so it
  never flickers back to "Pause".
- The same holds after a reload, and for a pause made from a command.

## Non-goals

- Making workers react faster, or changing how signals are stored.
- Changing Terminate.

## Approaches

1. **The API reports the requested state (picked).** `GET /api/supervisors`
   gives each supervisor its requested state beside the reported one. The
   signals are already loaded there, so it costs no query. It survives reloads
   and covers commands and other tabs.
2. **The browser remembers the click.** No API change, but it is lost on
   reload, misses commands, and can stick if someone else reverses the pause.

## Design

- **Go:** each supervisor gains a requested state: true when the pause of
  everything or its own pause is set. `paused` keeps meaning what the worker
  last reported.
- **Row button:** busy when requested and reported differ. The label follows
  the requested state: "Pausing…" or "Continuing…".
- **Pause all:** every row shows "Pausing…". The main button still becomes
  "Continue all" at once, so it can be undone.
- **Polling:** an action waits for its refresh before unlocking the buttons.
- **Checks:** a Go test for the new field, the frontend type check, and a
  rebuilt `dist`.

## Known limit

A process that is shutting down ignores new signals, so its button stays on
"Pausing…" until its running jobs finish and its row disappears.

## Left to the builder

The field's name and how `usePolling` exposes the end of a refresh.
