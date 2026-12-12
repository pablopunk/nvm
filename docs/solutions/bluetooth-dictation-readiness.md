# Bluetooth Dictation Readiness

## Problem

macOS can expose a live Bluetooth microphone stream while it changes from the
playback profile to the headset profile. Chromium supplies silent audio frames
during this interval, so stream creation, track state, recorder start, and the
first Web Audio frame do not mean that the microphone is ready.

## Electron contract

Start recording before readiness checks so that all audio delivered during
preparation is retained. The host start operation does not resolve until a
regular microphone has delivered a live frame or a Bluetooth microphone has
delivered stable usable input.

Bluetooth readiness requires a non-silent frame followed by two current frames.
Frame gaps longer than 250 ms reset readiness. A continuously delivered silent
stream becomes ready after five seconds because silence can be valid input and
the Web platform cannot distinguish device silence from operating-system
silence. Startup fails after seven seconds if neither condition is met.

Show a non-recording waiting state immediately. Show `Listening` only after
the host confirms microphone readiness. Resolve the device name asynchronously
and use it only while preparation remains active.

## Evidence

TypeWhisper issue 938 and pull request 994 reproduce the same AirPods failure
and use stable non-silent buffers with a silent fallback. The project reports
AirPods readiness between about 1.6 and 4.2 seconds. The macOS mic-keepwarm
project documents the underlying microphone wake and Bluetooth SCO negotiation
delay, and confirms that permanent instant startup requires keeping capture
open, with a persistent privacy indicator and reduced Bluetooth playback
quality.

## Native dictation

The macOS microphone opens on demand. The streaming helper owns permission and
device selection, so the app does not have to launch separate subprocesses for
those checks. The helper uses the selected device's native rate with short Core
Audio buffers. It falls back to the AVFoundation capture session if the queue
fails to open or delivers no PCM. Both paths feed the same 16 kHz PCM pipeline.

Hex waits for input before playing its start sound because opening audio output
delayed the first input on macOS. Nevermind likewise defers system output mute
until capture is ready and waits for the requested mute attempt before showing
`Listening`. Built-in and USB microphones are ready at the first frame,
including a silent one. Bluetooth microphones wait for signal above near-digital
silence followed by two frames, with a five-second fallback once frames begin
arriving. The audio is recorded during that wait.
[Hex first-audio policy](https://github.com/anomalyco/hex/blob/052ae25d9447cf07989c53bf9e3c34b4c981383b/src/dictation/audio/first_audio.rs)

For starts of at least 500 ms, `dictation.slow-start` shows how much time went
to opening and how much went to waiting for readiness. Compare both values on
the same Mac with built-in, USB and Bluetooth inputs. Check the first spoken
word and repeat with a disconnected preferred microphone to exercise fallback.
