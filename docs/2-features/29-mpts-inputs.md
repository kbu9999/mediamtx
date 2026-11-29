# MPTS inputs

MediaMTX can read a multi-program MPEG-TS (MPTS), separate its programs, and expose each program as an independent path.

This is useful when a DVB tuner or a tool such as DVBlast produces the full transport stream of a transponder: every TV or radio program becomes a normal MediaMTX path, without writing one configuration entry per channel.

## Configuration

```yaml
mptsInputs:
  arsat2:
    source: udp://239.0.0.1:1234
    pathPrefix: arsat2
    socketDirectory: /run/mediamtx-mpts
    includeEncrypted: false
    queueSize: 256
```

Parameters:

| Parameter | Description |
|-----------|-------------|
| `source` | Source of the MPTS. Supported schemes are `udp://` (raw UDP, unicast or multicast) and `file://` (absolute path). |
| `pathPrefix` | Prefix of the generated paths. Defaults to the input name. |
| `socketDirectory` | Directory used for the internal Unix sockets. Defaults to the system temporary directory. |
| `includeEncrypted` | Include programs that contain a conditional access descriptor. They cannot be decoded without a CAM. Defaults to `false`. |
| `queueSize` | Number of packets buffered per program before dropping. Defaults to `256`. |

The input name (for example `arsat2`) is only used for logging and as the default `pathPrefix`.

## Generated paths

Programs are named `<pathPrefix>/<program_number>`, where `program_number` is the MPEG-TS service identifier from the PAT. For example:

- `arsat2/1`
- `arsat2/2`

Each generated path is a normal path: it can be read with RTSP, HLS, WebRTC, SRT, recorded, forwarded and inspected through the Control API.

Paths are created and removed automatically when a program appears or disappears in the PAT/PMT. If a program changes its PMT, the corresponding path is restarted so that the new tracks are loaded.

## Input requirements

- Use raw UDP. If the producer emits RTP, disable it (for example, DVBlast's `/udp` option).
- The MPTS must contain a PAT and at least one PMT.
- Encrypted programs require a CAM or an external descrambler; MediaMTX does not descramble.
- MediaMTX does not tune DVB hardware. Tune the card and produce the multiplex with DVBlast, `dvbv5-zap` or a similar tool.

For a 24/7 service, point DVBlast at the transponder and let it emit the full multiplex over UDP, then let MediaMTX perform the per-program demultiplexing.

## Codec compatibility

HLS supports the following codecs:

- Video: H.264, H.265, AV1, VP9.
- Audio: AAC, Opus, FLAC.

Programs that use other codecs are still separated and can be read through RTSP, but they cannot be packaged into HLS. Subtitles and E-AC3 are not currently exposed as HLS tracks.
