# Stock StackChan: Gemini Live playback comparison

I compared the same reply on one stock device without flashing it. The original PCM and a server-side Opus decode sounded clean. The server wrote 165 packets without a write error, 54.4–65.6 ms apart. Local WebSocket replay still sounded choppy. Disabling captions, lowering gain alone and delaying the first packet did not eliminate the artifacts.

I then replayed the same 24 kHz mono PCM twice per connection at −6 dB, with the same initial delay and no decoder reset requested between passes. I checked the Opus TOC rather than inferring the mode from the sample rate.

| Packet duration | Observed mode | First / second pass, approximate | Listening result |
|---|---|---|---|
| 60 ms | Hybrid SWB, three 20 ms frames | 11.26 / 9.92 s | choppy |
| 20 ms | Hybrid SWB, one 20 ms frame | 10.42 / 9.89 s | choppy |
| 60 ms | SILK WB, one 60 ms frame | not measured | no audible glitches reported |

Each reference pass was 9.90 s. I estimated durations by aligning a phone recording to the decoded reference, not from device counters. The last run used libopus VoIP with maximum bandwidth set to wideband. This limits encoded bandwidth, not PCM amplitude. It does not force a specific mode for all signals. I cannot infer the factory cloud settings, CPU usage or packet loss from these observations. [Upstream #145](https://github.com/m5stack/StackChan/pull/145) documents decoder scheduling on another unit.

## Full-gain LAN comparison before changing Gemini startup

I kept 24 kHz mono, 0 dB, 60 ms SILK WB speech and one start/stop pair. Waiting 300 ms without audio still left a startup glitch. I then compared identical packets: five encoded silent frames from a separate encoder followed by the same 165 speech packets twice. Only delivery timing changed.

| After five silent frames | First / second pass | Listening result |
|---|---|---|
| One packet every 60 ms | 10.11 / 9.90 s | startup glitch |
| First three speech packets together, then one every 60 ms | 9.90 / 9.90 s | no glitches reported |

I sent silence at 60–300 ms and started speech at 360 ms. With a two-packet lead I waited 180 instead of 60 ms after the last packet to keep the stop deadline unchanged. I aligned both recordings against the continuous decode. The baseline accumulated about 210 ms in steps, including shifts near 0.18, 0.96, 2.16 and 8.16 s. With the lead, 358 high-correlation windows matched across passes at separations of 9899.96–9900.13 ms. These overlapping windows describe one replay, not independent trials. This is consistent with better device buffering, not proof of underruns or a live-network result. The silent prefix adds 300 ms before speech.

## Live baseline before changing pacing

I checked one live Gemini reply with captions and no gain reduction. All 204 packets were SILK WB (configuration 11). One of 203 backend send intervals was 119.423 ms; the other 202 averaged 59.998 ms. There were no backend write errors. An occasional glitch was reported, but I cannot match it to a particular packet. The backend can skip an entire tick when its queue runs dry; these measurements do not establish why this interval was long or when the device received the packets.
