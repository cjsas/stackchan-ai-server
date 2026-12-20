# Stock StackChan: Gemini Live playback comparison

I compared the same reply on one stock device without flashing it. The original PCM and a server-side Opus decode sounded clean. The server wrote 165 packets without a write error, 54.4–65.6 ms apart. Local WebSocket replay still sounded choppy. Disabling captions, lowering gain alone and delaying the first packet did not eliminate the artifacts.

I then replayed the same 24 kHz mono PCM twice per connection at −6 dB, with the same initial delay and no decoder reset requested between passes. I checked the Opus TOC rather than inferring the mode from the sample rate.

| Packet duration | Observed mode | First / second pass, approximate | Listening result |
|---|---|---|---|
| 60 ms | Hybrid SWB, three 20 ms frames | 11.26 / 9.92 s | choppy |
| 20 ms | Hybrid SWB, one 20 ms frame | 10.42 / 9.89 s | choppy |
| 60 ms | SILK WB, one 60 ms frame | not measured | no audible glitches reported |

Each reference pass was 9.90 s. I estimated durations by aligning a phone recording to the decoded reference, not from device counters. The last run used libopus VoIP with maximum bandwidth set to wideband. This limits encoded bandwidth, not PCM amplitude. It does not force a specific mode for all signals. I cannot infer the factory cloud settings, CPU usage or packet loss from these observations. [Upstream #145](https://github.com/m5stack/StackChan/pull/145) documents decoder scheduling on another unit.

For live use I want the same bandwidth limit without the test attenuation. The listening result above is for local replay only; full-gain live playback and captions need a separate device check.
