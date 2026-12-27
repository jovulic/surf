# D-0004 PipeWire audio subsystem

**Status:** DECIDED
**Area:** CONTAINER

## Context

Modern browsers probe audio device enumeration during page execution. Containers without a running audio server report empty device lists or errors that signal headless automation (T-01, C-02).

## Decision

- Run PipeWire, WirePlumber and `pipewire-pulse` with virtual sinks inside the Container, as described in [CONTAINER](../engineering/11_CONTAINER.md).

## Why

- PipeWire is the modern Linux multimedia standard, runs unprivileged and responds authentically to Chromium audio probing without host audio hardware.

## Options considered

- PulseAudio. Deselected due to heavier daemon footprint and older session management compared to PipeWire.
- ALSA dummy loopback (`snd-aloop`). Deselected because loading kernel loopback modules requires elevated host capabilities (`CAP_SYS_ADMIN`).
- Disabled audio (`--disable-audio`). Deselected because empty `enumerateDevices()` responses break platform authenticity.

## Consequences

- Audio services start after D-Bus and Cage inside the Container supervision tree and add a small resident memory footprint.
