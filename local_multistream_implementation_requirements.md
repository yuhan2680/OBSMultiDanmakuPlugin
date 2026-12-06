# Local Multistream & Multi-Chat Aggregator

**Implementation Requirements Specification**  
Version: 1.0 (proposed baseline) | Date: 2026-12-06  
Target release: Windows x64 portable executable | Status: Ready for prototype implementation, subject to the integration gates in Section 12

## 1. Product definition

Build a local, single-executable application that accepts one live video/audio stream from OBS Studio (or a compatible RTMP encoder), relays it simultaneously to YouTube Live, Bilibili Live and Twitch, and presents the corresponding live chat and danmaku events in one private operator console.

The application is a personal broadcasting utility, not a hosted restreaming service. All media routing, platform connections, configuration, credentials and UI state run on the broadcaster's computer. The application communicates directly with the destination platforms. No vendor-operated backend, cloud relay, account server or external database is required.

### 1.1 Product goals

- One incoming OBS stream, up to three independently managed platform outputs.
- One operator console for all supported platform chats, with clear source attribution and policy-aware display.
- One downloadable executable, with all application assets and runtime libraries embedded. No separate FFmpeg, MediaMTX, Python, Node.js, Docker or installer required.
- No transcoding in the initial release: preserve the encoder's compressed video and audio.
- Graceful failure isolation: a failing output or chat adapter must not interrupt healthy outputs.
- Simple configuration, private-by-default operation and a maintainable path to additional platforms.

### 1.2 Scope and assumptions

| Item | MVP requirement |
|---|---|
| Operating system | Windows 10/11 x64 first; other targets are future work |
| Deployment | Single user, single machine, one running application instance |
| UI | Embedded local web console opened in the existing system browser |
| Input | One OBS RTMP publisher on the same computer |
| Output | YouTube Live, Bilibili Live, Twitch; optional generic RTMP(S) destination |
| Video/audio | One H.264/AVC video track and one AAC-LC audio track |
| Platform stream keys | Manually supplied in platform creator dashboards |
| Chat | Receive-only, for the broadcaster's own configured channels/rooms |
| Chat persistence | Session memory only; no chat archive by default |
| Distribution | One executable; per-user settings and OS credential-vault records may be created at runtime |

The browser is an operating-environment dependency, not a separate application installation. A local HTTP listener is an internal UI mechanism, not an Internet-facing service. OBS is the external media producer, not a bundled dependency. Platform APIs require Internet access and eligible platform accounts. The Windows-first scope and browser-based UI are design assumptions, not previously specified user requirements.

### 1.3 Explicit non-goals

Cloud relay or multi-tenancy; account hosting; Kubernetes or containers; screen capture, recording, editing or encoding; per-platform transcoding; HLS playback or video preview; arbitrary third-party room surveillance; public chat overlay; cross-platform message forwarding, automatic replies or moderation; donation processing; chat analytics and history export; automatic platform broadcast creation or title synchronization. These are not MVP deliverables.

## 2. Technical selection and rationale

### 2.1 Selected stack

| Component | Selected implementation | Reason |
|---|---|---|
| Language/runtime | Go 1.26 or later compatible supported release | Native executable, simple deployment, network concurrency, context cancellation |
| RTMP media protocol | `github.com/bluenviron/gortmplib` | In-process RTMP client and server, RTMPS, H.264/AAC, republish examples; MIT [R1, R2] |
| Relay orchestration | Application-owned Go media hub and output supervisors | Small application-specific layer; independent lifecycle and bounded queues |
| UI | Go `net/http`, `embed`, static HTML/CSS/TypeScript | Embedded assets; no packaged browser, WebView2 installer, or JS runtime required |
| UI event transport | Server-Sent Events (SSE) plus local JSON HTTP commands | Simple one-way chat/status delivery; no extra UI transport dependency |
| Platform WebSockets | `github.com/coder/websocket` | Context-aware WebSocket client for Twitch and Bilibili [R4] |
| YouTube REST / auth | `google.golang.org/api/youtube/v3`, `golang.org/x/oauth2` | Supported API client and installed-app OAuth [R5, R7] |
| YouTube live chat | `google.golang.org/grpc`, `google.golang.org/protobuf`, official `stream_list.proto` | Low-latency official streaming client [R6, R8] |
| Twitch chat | Official EventSub WebSocket + small typed Helix HTTP client | No public webhook endpoint; public-client OAuth; narrow dependency surface [R9-R12] |
| Bilibili chat | Official Live Open Platform API + Go binary-frame adapter | Implement only the missing protocol glue; reference existing clients [R13-R15] |
| Bilibili compression | Go `compress/zlib`; `github.com/andybalholm/brotli` if required | Decode compressed event payloads using existing libraries |
| Settings | Versioned local JSON, atomic replacement | No database or migration service needed |
| Secrets | `github.com/zalando/go-keyring` backed by Windows Credential Manager | No cleartext stream keys or refresh tokens in JSON [R16] |
| Logging/testing | `log/slog`, `testing`, `httptest`, `net`, `crypto/tls` | Built-in tools; no extra runtime |

Use static TypeScript compiled at build time (plain DOM or a small UI library only if justified). Commit the generated protobuf bindings, and embed the compiled frontend, icons, default settings and license notices into the executable. The release must not require a frontend development server.

Pin exact dependency versions and checksums after the proof-of-concept. Do not assume upstream main-branch API compatibility. The current gortmplib documentation requires Go 1.26 or newer; compatibility must be established against the chosen tagged version [R2].

### 2.2 Alternatives considered

| Alternative | Advantages | Decision |
|---|---|---|
| Go + gortmplib + embedded local UI | One application binary; direct RTMP/RTMPS support; little packaging overhead | **Selected** |
| Go + Wails | Native desktop window and embedded frontend; Go backend | Optional later; Windows needs WebView2 runtime [R17] |
| Rust + rml_rtmp + Tauri | Strong systems language; RTMP session library; native desktop UI | Viable alternative; more network/session integration and desktop runtime packaging [R18] |
| MediaMTX as separate executable | Mature standalone media router; useful protocol behavior and examples | Reference and test counterpart, not a runtime dependency [R3] |
| Embed/extract FFmpeg or MediaMTX | Fast integration, broad media features | Rejected for MVP: auxiliary process/extraction, greater complexity and licensing/packaging review |
| Electron / Node.js / Python | Many ready-made chat SDKs | Rejected for primary application: heavier packaging or additional runtime components |
| OBS multiple-output plugin | Convenient relay on the broadcaster machine | Reference only: ties the product to OBS plugin installation and does not solve private multi-chat |

The main selection criterion is a genuinely self-contained relay, not the number of supported codecs. Since OBS already performs compression, implementing a small in-process packet relay is more appropriate than packaging a general-purpose transcoding engine.

**Fallback decision:** If the pinned gortmplib fails interoperability or timestamp/reconnect tests, evaluate Rust `rml_rtmp` or a minimal adaptation of the MediaMTX implementation. Do not introduce an external FFmpeg process or embedded executable without revisiting the single-executable requirement. This is a release-blocking spike, not a proven benchmark result.

### 2.3 Existing projects: reuse vs. reference

| Repository | Disposition | What to inspect or reuse |
|---|---|---|
| [bluenviron/gortmplib](https://github.com/bluenviron/gortmplib) | Direct Go dependency | `server`, `client-republish`, publish/read examples, codec and TLS handling |
| [bluenviron/mediamtx](https://github.com/bluenviron/mediamtx) | Reference/test peer | RTMP handling, publisher lifecycle and forwarding patterns |
| [googleapis/google-api-go-client](https://github.com/googleapis/google-api-go-client) | Direct dependency | YouTube video/live chat metadata lookup |
| [grpc/grpc-go](https://github.com/grpc/grpc-go) | Direct dependency | Generated official YouTube streaming client |
| [coder/websocket](https://github.com/coder/websocket) | Direct dependency | Official platform WebSocket connections |
| [xfgryujk/blivedm](https://github.com/xfgryujk/blivedm) | Reference and permitted porting | Official Open Platform example, authentication, framing, compression, heartbeat, event decoding; Python, MIT [R14] |
| [simon300000/bilibili-live-ws](https://github.com/simon300000/bilibili-live-ws) | Reference only | Open Platform WebSocket packet parser and event types |
| [twurple/twurple](https://github.com/twurple/twurple) | Reference only | EventSub and token lifecycle patterns; TypeScript |
| [Its-donkey/kappopher](https://github.com/Its-donkey/kappopher) | Optional evaluation | Go Helix/EventSub SDK; adopt only if public-client auth and WS lifecycle pass tests [R19] |
| [xinyuzjj/junlive](https://github.com/xinyuzjj/junlive) | Reference only | Desktop multi-platform chat adapter design; core project MIT, third-party terms separate [R20] |
| [caesarakalaeii/all-chat](https://github.com/caesarakalaeii/all-chat) | Architecture reference only | Event normalization and operator UX; AGPL-3.0, do not copy code without license review [R21] |
| [datarhei/restreamer](https://github.com/datarhei/restreamer) | UX reference only | Destination configuration and status display |
| [steveseguin/social_stream](https://github.com/steveseguin/social_stream) | UX reference only | Multi-source chat presentation |

Do not bundle or fork entire multi-platform applications. The media protocol library is reusable directly; chat protocol examples are predominantly cross-language references. Prefer platform documentation over unofficial endpoint behavior.

## 3. Architecture

```text
                         LOCAL COMPUTER
  +-------------+      +----------------------------------------+
  | OBS Studio  |      | Single executable (Go)                 |
  | H.264 + AAC |----->| Loopback RTMP ingest                   |
  +-------------+ RTMP |      |                                 |
                       |      v                                 |
                       | Media hub / codec configuration cache  |
                       |      |                                 |
                       |      +--> Output worker: YouTube ------+--> YouTube ingest
                       |      +--> Output worker: Bilibili -----+--> Bilibili ingest
                       |      +--> Output worker: Twitch -------+--> Twitch ingest
                       |                                        |
                       | YouTube chat adapter <-----------------+--- Google gRPC
                       | Bilibili chat adapter <----------------+--- Open Platform WSS
                       | Twitch chat adapter <------------------+--- EventSub WSS
                       |      |                                 |
                       | Normalize / deduplicate / event buffer  |
                       |      |                                 |
                       | Session controller + Local HTTP/SSE    |
                       +------+---------------------------------+
                              | loopback only
                       +------v---------+
                       | Private console|  system browser
                       +----------------+
```

The application is a modular monolith. No external IPC, message broker or service discovery. Each output supervisor and each chat adapter runs independently under a cancellable context. Media buffers, chat buffers and UI subscribers must be separate. Chat or UI congestion must never block the ingest read loop.

### 3.1 Proposed source tree

```text
cmd/multistream/main.go
internal/
  app/                   session controller and lifecycle
  config/                versioned settings, validation
  secrets/               OS vault abstraction
  media/
    rtmp/                gortmplib integration
    hub/                 immutable encoded packet fan-out
    output/              destination supervisors
  platform/
    youtube/             REST, OAuth, gRPC
    bilibili/            signed API, WSS, protocol parser
    twitch/              OAuth, Helix, EventSub
  chat/                  event schema, dedupe, bounded buffers
  localui/               embedded assets, HTTP routes, SSE
  diagnostics/           metrics and sanitized logs
  testutil/              local protocol peers and fixtures
proto/youtube/           official proto, generated Go bindings
web/                     UI sources and build output
licenses/                third-party license notices
```

## 4. Functional requirements

The terms **MUST**, **SHOULD**, and **MAY** denote mandatory, recommended, and optional behavior. P0 requirements are release gates for the MVP; P1 items are enhancements.

### 4.1 Startup and configuration

| ID | Priority | Requirement |
|---|---|---|
| APP-01 | P0 | Launch by double-click or CLI. Start a single instance and open the local console; report its URL if browser launch fails. |
| APP-02 | P0 | Bind UI and RTMP ingest exclusively to loopback (`127.0.0.1`; explicitly support IPv6 only if implemented). Never bind all interfaces by default. |
| APP-03 | P0 | Configure each target independently: label, enable state, ingest URL, stream key, and platform chat identifier/credential reference. |
| APP-04 | P0 | Persist non-secret preferences in a versioned settings file under the user's application-data directory. Store credentials separately. |
| APP-05 | P0 | Provide OBS connection instructions, copyable server URL and masked local stream key. Allow the ingest port to be changed if occupied. |
| APP-06 | P0 | Provide explicit start/stop-all, per-target enable/disable, and separate chat connect/disconnect controls. |
| APP-07 | P0 | Keep the relay active when the browser tab closes; an explicit Exit action or process termination ends it. Make this behavior visible. |
| APP-08 | P1 | Add profiles, import/export of non-secret settings, and optional start minimized/native desktop shell. |

Recommended initial OBS settings: service **Custom**, server `rtmp://127.0.0.1:1935/live`, stream key generated locally by the application. The actual ingest path and key must match the implementation's RTMP connect/publish handling. No fixed publicly known ingest key.

### 4.2 Media ingest and forwarding

| ID | Priority | Requirement |
|---|---|---|
| MED-01 | P0 | Accept a single authenticated RTMP publisher. Reject a second publisher and unexpected publish paths without affecting the current session. |
| MED-02 | P0 | Validate H.264/AVC and AAC-LC tracks and reject unsupported track combinations with a useful OBS configuration error. |
| MED-03 | P0 | Relay encoded video and audio without decoding/re-encoding; retain valid timing, codec configuration and synchronization. |
| MED-04 | P0 | Open a separate RTMP or RTMPS publish connection per enabled destination. Support platform-supplied URL/key formats, including query parameters. |
| MED-05 | P0 | Permit a destination to be added or stopped while the OBS publisher and other outputs continue. |
| MED-06 | P0 | Recover independently from output disconnects, connection timeouts, and recoverable remote errors, with bounded exponential backoff and jitter. |
| MED-07 | P0 | On new/reconnected output, send valid codec configuration and begin at a suitable video keyframe; avoid forwarding undecodable partial GOPs. |
| MED-08 | P0 | Expose connection state, bytes sent, measured throughput, retry count and sanitized last error per destination. |
| MED-09 | P0 | On input disconnect, stop or close output sessions, show waiting-for-input state, and automatically resume enabled targets when the authorized publisher returns. |
| MED-10 | P0 | Stop all output sessions cleanly on explicit shutdown; cancel blocked I/O and release listener sockets. |
| MED-11 | P0 | Validate RTMPS certificates and hostnames. Prefer provider-supported RTMPS endpoints; warn when using plain outbound RTMP. |
| MED-12 | P1 | Generic user-defined RTMP(S) destination and opt-in platform ingest health checks; no cloud media fallback. |

#### Packet relay implementation constraints

- Use the library's server-side read and client-side publish APIs. Normalize to an internal encoded media access-unit/packet type; never implement RTMP handshake, chunking or AMF from scratch.
- Cache active video/audio codec parameters, relevant stream metadata and enough synchronization state to initialize each output correctly. Handle codec changes by reinitializing outputs when necessary.
- Preserve source DTS/PTS relationships, including H.264 composition offsets, timestamp wrap/discontinuities, and AAC configuration. Timestamp rebasing is allowed only if it preserves timing and A/V sync.
- Treat payload buffers as immutable after publication. Copy any library-owned mutable data before asynchronous fan-out. Do not hold a global hub lock while writing to an output socket.
- Each output has its own bounded queue, I/O deadlines, and cancelable worker. Suggested initial queue cap: 2 seconds of media or 8 MiB, whichever is reached first. On overflow, reset the affected output and resume at a new keyframe; never block the input or arbitrarily drop interdependent video frames while keeping the stream alive.
- Recommended retry schedule: approximately 1, 2, 4, 8, 16, then 30 seconds with jitter, capped at 30 seconds. Invalid credentials, unsupported codecs and permission denials require operator intervention instead of an endless fast retry loop.
- Distinguish **publishing** (the remote RTMP connection accepted media) from **live confirmed** (provider confirms public broadcast). Manual broadcast preparation may be necessary, especially YouTube and Bilibili. Never label a successful socket write as confirmed viewer availability.

### 4.3 Destination and session lifecycle

```text
Input:    IDLE -> LISTENING -> RECEIVING -> WAITING_FOR_INPUT
                            -> STOPPING -> IDLE

Output:   DISABLED -> WAITING_FOR_INPUT -> CONNECTING
          -> PUBLISHING -> RETRY_WAIT -> CONNECTING
          -> ACTION_REQUIRED (auth/configuration error)
          -> STOPPING -> DISABLED

Chat:     DISCONNECTED -> AUTHORIZING -> CONNECTING -> CONNECTED
          -> RETRY_WAIT -> CONNECTING
          -> ACTION_REQUIRED / ENDED -> DISCONNECTED
```

Media and chat state are deliberately independent. The operator can open chat before going live, keep chat open after an output stops where the API allows, and reconnect a chat adapter without touching the relay. Use session generation identifiers to reject stale asynchronous callbacks after a target is restarted.

### 4.4 Chat and danmaku

| ID | Priority | Requirement |
|---|---|---|
| CHAT-01 | P0 | Receive text chat/danmaku from the operator's configured YouTube, Bilibili and Twitch channels using authorized integrations. |
| CHAT-02 | P0 | Display source platform, channel/room, author, message, received time and connection status. Retain original author spelling and Unicode text. |
| CHAT-03 | P0 | Show the platforms in one private console, with source-specific lanes and filters. A mixed chronological feed is enabled only after the policy gate in Section 12. |
| CHAT-04 | P0 | Normalize supported message events to a common internal envelope while preserving source identity and provider-specific semantics. |
| CHAT-05 | P0 | Deduplicate retried/replayed events by stable provider event ID, scoped to platform and room. For events without IDs, use a short-lived conservative fingerprint only where safe. |
| CHAT-06 | P0 | Implement bounded in-memory chat history, pause/resume scroll, clear view, per-platform filter and disconnected/stale indicators. No durable chat history by default. |
| CHAT-07 | P0 | Handle platform keepalive, reconnect, rate limits, revoked authorization, and stream/chat termination without disturbing other adapters. |
| CHAT-08 | P0 | Render chat as untrusted text. Do not execute received HTML, JavaScript, links or markup automatically. |
| CHAT-09 | P1 | Display supported donations/gifts, subscriptions, memberships, emotes and deletion events with original currency/units and platform labels. |
| CHAT-10 | P1 | Support optional sound/visual alerts in the private console only, with operator controls. |

No cross-posting chat messages. No donation totals, combined viewer metrics, user-identity linking, public mixed overlay or retransmission of chat data to another service. The private console must not be marketed as a source for an OBS stream overlay.

### 4.5 Operator console

The single window/page should contain a compact status header (input state, codec, bitrate, uptime), a destination list (platform, masked configuration, output state, throughput, connect/stop controls), and a chat area (three labeled lanes, selected platform filter, scroll/clear, optional policy-approved chronological view). Settings expose only operator-relevant fields. Errors must clearly identify the failed layer and suggested next action, such as renewing credentials, checking a stream key or lowering the OBS bitrate.

A full video player is not required. Avoid local preview decoding, browser media protocol conversion and unrelated streaming production features.

## 5. Platform integration requirements

### 5.1 YouTube Live

**Media:** accept the RTMPS ingestion address and stream key from YouTube Studio. Do not require YouTube API authorization to relay video. The user prepares or starts the broadcast in YouTube Studio as necessary. RTMPS is preferred [R22].

**Chat:** user provides a live video ID or URL. Use `videos.list` with `liveStreamingDetails` to resolve `activeLiveChatId`. Where the operator authorizes their account, verify that the selected broadcast belongs to the operator's channel; support explicit metadata error states for waiting, offline, disabled or missing chat.

Use the official `stream_list.proto` with generated Go gRPC bindings. Request `id`, `snippet`, and `authorDetails`. Use the documented `liveChatMessages.streamList` API, maintain the latest `nextPageToken`, and reopen the stream when the server closes it or on reconnect. Current documentation describes approximately ten-second streams; normal server closure is not an exceptional outage [R6, R8]. Deduplicate message IDs and handle offline/ended responses. If a fallback is needed, implement `liveChatMessages.list` and obey `pollingIntervalMillis` [R23]. Never perform tight unbounded polling.

**Authorization:** use a Google Desktop OAuth client with system-browser authorization, PKCE and verified loopback state. Request `youtube.readonly` for receive-only operation. Use the API key option only for public chat in permitted scenarios; a key alone does not establish channel ownership. Support user-supplied OAuth client configuration for personal builds. Do not treat an installed-app client secret as confidential. Project verification, quota and consent-screen requirements depend on distribution [R7].

**Reference:** official Google Go client and gRPC guide; `YouTube.js` may be consulted for comparison but unofficial InnerTube endpoints are not an automatic fallback for quota, consent or policy failures.

### 5.2 Bilibili Live

**Media:** user starts/prepares the room in Bilibili's own interface and supplies the current RTMP ingestion URL and key. Treat the key/address as potentially short-lived. Do not scrape browser cookies or assume that a chat authorization grants broadcast-control privileges.

**Chat:** use the authorized Bilibili Live Open Platform client-mode integration. Required inputs are a permitted developer/application ID, access key, access secret, and broadcaster identity code, subject to current onboarding requirements [R13, R15]. The exact authorized integration and delivery mode must be validated before release.

1. Submit the signed `POST /v2/app/start` request following the official signing/header rules and use a 64-bit application ID.
2. Use the returned WebSocket address, authentication body and game/project ID. Validate the endpoint scheme and TLS.
3. Authenticate the WebSocket session; implement the documented binary packet format, message operation/version handling, JSON decode, and zlib/Brotli decompression as required. Enforce compressed and decompressed size limits and recursion limits.
4. Maintain the WebSocket heartbeat and separate project heartbeat. The official project heartbeat interval is 20 seconds; handle lost/revoked sessions and recovery [R13].
5. Decode official Open Platform chat events (for example, the applicable `LIVE_OPEN_PLATFORM_DM` event). Add gifts and paid-message types only when approved and covered by fixtures. Do not confuse unofficial `DANMU_MSG` payload schemas with Open Platform event schemas.
6. On disconnect/exit, perform a best-effort `POST /v2/app/end` for the active project session, with a bounded timeout and explicit error reporting if cleanup fails.

Use `blivedm` as the primary reference for the official handshake and parsing, rather than running Python at runtime [R14]. Keep the Bilibili adapter isolated because its authorization and event formats can change.

**Critical local-only constraint:** a public executable cannot safely protect an application-wide Bilibili access secret from its users. Never compile a shared developer secret into the binary. For an eligible personal deployment, allow the operator to enter their own approved credentials and save them in their OS vault. Confirm with Bilibili that this direct-client use and credential handling are permitted for the intended project type. If the platform requires a confidential remote signing service or denies the required access, mark Bilibili chat unavailable and retain its media relay; do not bypass the restriction via an undocumented cookie-based adapter. Full three-platform chat remains an unmet requirement until this gate passes.

### 5.3 Twitch

**Media:** use the creator dashboard stream key and a provider-supplied ingest URL, preferring the secure template where available. No Twitch OAuth token is required for the manual-key media path [R24].

**Chat:** register a Twitch Public client and use PKCE-enhanced Authorization Code Grant in the system browser with an approved loopback redirect URI; Device Code Grant is a secondary supported option. Do not ship a confidential client secret [R9, R10]. Request the minimum `user:read:chat` scope. Resolve and verify the user/broadcaster IDs via Helix; use the operator's own channel in the MVP.

Connect to EventSub WebSocket. Wait for the welcome/session ID, create the `channel.chat.message` subscription using the user access token and matching `user_id`, and process notifications [R11, R12]. Handle documented keepalive, reconnect URL migration, revocation, unexpected disconnection and subscription recreation. Distinguish service-provided migration (where subscriptions transfer) from fresh connections (where they must be recreated). Deduplicate EventSub notification IDs and chat message IDs.

Follow Twitch token validation and refresh requirements. Serialize refresh operations and safely replace rotated tokens. On invalid/revoked credentials, stop retries and request reauthorization. Add chat notifications and other event types only if their scopes and account conditions are met. Use official EventSub rather than legacy IRC as the MVP path.

## 6. Internal interfaces and data model

The following is a conceptual Go contract, not a promise about exact upstream library API signatures.

```go
type MediaRelay interface {
    Start(ctx context.Context, cfg IngestConfig) error
    EnableTarget(ctx context.Context, targetID string) error
    DisableTarget(ctx context.Context, targetID string) error
    Snapshot() MediaStatus
    Close(ctx context.Context) error
}

type ChatAdapter interface {
    Platform() Platform
    Run(ctx context.Context, cfg ChatConfig, emit func(ChatEvent),
        status func(ChatStatus)) error
}

type ChatEvent struct {
    Platform      Platform
    RoomID        string
    EventID       string       // may be absent on some providers
    Kind          EventKind    // message, gift, membership, deletion, etc.
    AuthorID      string       // optional, platform scoped
    AuthorName    string
    Text          string
    PublishedAt   time.Time    // optional provider time
    ReceivedAt    time.Time    // local receipt time
    Amount        *Money       // optional; exact decimal and currency
    SourceUnits   string       // optional provider-specific units
    RelatedID     string       // optional deletion/reference target
}
```

Every provider field is optional unless the corresponding API guarantees it. IDs must never be assumed globally unique. Use receive order for cross-provider chronological presentation to avoid artificial ordering from unsynchronized clocks; retain provider timestamps for display when available. Do not retain full raw provider payloads or credentials in UI events. Preserve unknown event types safely without silently classifying them as payments or messages.

### 6.1 Configuration model

Non-secret settings: schema version, listener port, target IDs and names, platform, public ingest base URL where safe, enable state, chat video/channel/room reference, and credential-vault references. Treat any URL containing a key, signed query or authentication parameter as secret. Persist such URLs only in the credential store. Runtime state (tokens, queue contents, chat text, reconnect counters) is not configuration.

Use atomic writes and restrictive user-level permissions. On corrupt configuration, preserve the old file and offer safe recovery; never silently reset credentials or start streaming to unknown destinations. Do not allow arbitrary code execution through configuration.

## 7. Local UI API

Use a narrow same-origin JSON API and SSE event stream. Illustrative routes:

| Route | Function |
|---|---|
| `GET /` | Embedded application UI |
| `GET /api/status` | Input, destination and adapter state |
| `GET /api/events` | Authenticated SSE status/chat events |
| `GET /api/config` | Sanitized settings only |
| `PUT /api/config` | Validate and persist settings |
| `POST /api/session/start` / `stop` | Arm/disarm the relay |
| `POST /api/targets/{id}/start` / `stop` | Enable/disable a single target |
| `POST /api/chat/{id}/connect` / `disconnect` | Independent chat lifecycle |
| `POST /api/auth/{platform}/begin` | Start official authorization flow |
| `POST /api/exit` | Explicit application shutdown |

These are internal, non-public interfaces. The UI must not expose a generic HTTP proxy, public API, chat export or remote command endpoint. Use typed request/response models and reject unknown or malformed commands. UI event queues are bounded; reconnecting clients receive a current status snapshot and limited session chat history rather than blocking producers.

## 8. Non-functional requirements and resource budget

### 8.1 Baseline performance targets

The following are proposed acceptance budgets, not measured claims. Validate on a declared Windows x64 reference PC (suggested: four logical CPU cores, 8 GB RAM) with a stable network, excluding OBS and browser resource use.

| Metric | Proposed MVP target |
|---|---|
| Distribution | One `.exe`, target <= 60 MiB; no sidecar runtime binaries |
| Cold startup | Console usable within 5 seconds on reference PC |
| Media workload | H.264/AAC, approximately 6 Mbps combined, three simultaneous outputs |
| Relay CPU | Average <= 10% of total reference-PC CPU under normal relay load |
| Relay memory | Steady-state working set <= 200 MiB, excluding external browser |
| Added relay latency | P95 <= 500 ms from local ingest to outgoing write under healthy network; excludes platform playback latency and reconnect/keyframe wait |
| Chat UI latency | P95 <= 500 ms from adapter receipt to UI render at 100 events/s aggregate |
| Queue limits | Explicit per-output byte/time cap; bounded per-adapter/UI event queues; 5,000 visible messages maximum |
| Soak | 4-hour three-output test without unbounded memory/handle/goroutine growth |

Start with H.264/AAC-LC, SDR, CBR, a 2-second keyframe interval, 720p30/60 or 1080p30 as supported by the configured platforms. Suggested test bitrate is 4-6 Mbps total, not an assertion that every platform recommends that setting. OBS controls quality; the app warns on incompatible formats or settings, rather than silently transcoding.

### 8.2 Local uplink cost

Unlike a cloud relay, all three outbound media streams consume the broadcaster's own Internet upload bandwidth. For total source bitrate B and N outputs, approximate upload is N * B (plus protocol overhead and retransmissions). A local loopback OBS input does not itself consume Internet uplink.

Example: 6 Mbps x 3 outputs = 18 Mbps sustained upload. Reserve about 30% headroom (approximately 24 Mbps reliable available upload for this example). Outbound transfer is roughly 8.1 GB per hour in decimal units before overhead. A single weak uplink can affect all targets even with correct software isolation. Provide a bitrate/headroom warning and clearly report per-target connection health.

## 9. Security, privacy and platform policies

### 9.1 Security requirements

- Bind local UI and RTMP input to loopback. Use a randomly generated ingest credential, a randomized UI session bootstrap token, an authenticated same-origin session and strict Host/Origin validation to prevent DNS rebinding and cross-site request forgery. Disable permissive CORS. OAuth callbacks require independent state/PKCE validation.
- Bootstrap the browser session without putting a long-lived credential in the query string, logs or referrer. A short-lived single-use fragment token exchanged for a session is one acceptable design. Set HttpOnly and appropriate SameSite attributes for cookies, use a restrictive Content Security Policy, and require CSRF protection on state-changing requests.
- Use OS credential storage for stream keys, tokens, signed ingest URLs, Bilibili credentials and any sensitive identity codes. If a vault is unavailable or rejects a token size, offer session-only storage; never silently downgrade to plaintext. Provide explicit clear/disconnect/revoke actions where supported.
- Return masked settings to the browser. Secret-entry forms may submit new credentials, but never retrieve an existing cleartext value. Sanitize error messages, tracebacks, URLs and diagnostic output. Keep provider tokens out of the command line.
- Validate outbound URL schemes, host/port parsing and redirect behavior. Built-in provider connections use documented endpoints. Generic RTMP(S) targets require explicit user intent; reject loopback/self-relay loops and unsafe schemes.
- Verify all outbound TLS certificates. Enforce network deadlines, message/frame sizes, decompression limits, and limits on queues and concurrent sessions. Do not trust received chat content or remote metadata.
- No telemetry, analytics, crash uploads, chat export or auto-update network access by default. An explicit diagnostics export contains only redacted operational metadata, not chat bodies or secrets.

### 9.2 Policy and licensing

**Twitch:** simultaneous broadcasting is subject to Twitch's simulcast terms, including a comparable Twitch viewer experience and restrictions on mixing other platform activity into the Twitch stream [R25]. The operator console is private. Do not supply a mixed chat broadcast overlay, forwarding bot or promotional links that direct Twitch viewers to another stream.

**YouTube:** the API policy limits aggregation, derived metrics, retention and redistribution of API data, and requires clear YouTube source attribution [R26, R27]. A private console for an authorized channel owner is the intended use, not proof that every mixed-feed design is permitted. Ship source-separated views by default. Enable a combined chronology only after confirming that the specific authorized use and presentation comply. Do not combine audience metrics or create shared archives. No unofficial API as a workaround for compliance, quota or authorization issues.

**Bilibili:** use the approved application scope and broadcaster authorization. Validate the permissible direct-client model, credential handling, and event rights. Credentials or reverse-engineered interfaces must not be used to circumvent access controls or service restrictions.

**Dependencies:** prefer permissively licensed libraries. Preserve upstream license and copyright notices in an embedded About/Licenses view. Maintain an SBOM, pin source versions, run dependency vulnerability checks and review transitive licenses. `gortmplib` and `blivedm` are MIT; the Google Go client is BSD-3-Clause; `all-chat` is AGPL-3.0 [R1, R5, R14, R21]. Avoid importing AGPL code into the application unless the resulting obligations are explicitly accepted. Verify all remaining library licenses at pinned versions before distributing. References are not permission to copy source or assets indiscriminately.

## 10. Testing and acceptance criteria

### 10.1 Test approach

Use deterministic in-process test peers for RTMP and RTMPS, TLS certificates from a test CA, local HTTP/WebSocket mocks, sanitized protocol fixtures, and real platform accounts for final interoperability checks. FFmpeg or MediaMTX may be used as external **development/test tools**, but must not be required by the released application.

| Test ID | Acceptance test | Passing condition |
|---|---|---|
| AT-01 | Single-file deployment | Copy only the executable to a clean supported Windows PC with a browser. Launch, configure and operate without installing auxiliary runtimes or starting a service. |
| AT-02 | Local-only access | Remote machine cannot reach either listener; unauthenticated/foreign-origin browser commands and wrong ingest keys are rejected. |
| AT-03 | Input validation | Valid H.264/AAC accepted; second publisher, bad key and unsupported codecs rejected without crashing or interrupting a healthy publisher. |
| AT-04 | Three-way media relay | OBS sends one stream; YouTube, Bilibili and Twitch receive and display the correct audio/video using eligible accounts and provider-supplied keys. |
| AT-05 | Output isolation | Disconnect or throttle one output for 60 seconds; the other two remain healthy, ingest continues and bounded queues do not grow indefinitely. |
| AT-06 | Dynamic target control | Enable, stop and restart one output during an active stream; new sessions receive codec configuration and start at a valid keyframe. |
| AT-07 | Codec/timestamp correctness | Decode output capture with a test peer; verify audio/video sync, B-frame timing where supported, long timestamps, codec changes and reconnect starts. |
| AT-08 | Input interruption | Stop OBS for 30 seconds and restart it; outputs transition to waiting and resume automatically without orphaned workers. |
| AT-09 | RTMPS validation | Valid test certificate connects; untrusted or mismatched certificates fail securely. |
| AT-10 | YouTube chat | Authorized own-channel text chat appears; gRPC closes/reopens with page token; duplicate messages are suppressed and ended chat is indicated. |
| AT-11 | Twitch chat | Public-client authorization, EventSub subscription, keepalive and reconnect migration work; revoked token prompts reauthorization. |
| AT-12 | Bilibili chat | Approved account/app credentials permit identity-code authorization, signed start, WebSocket auth, both heartbeat mechanisms, text danmaku and end cleanup. |
| AT-13 | Chat isolation | Drop one adapter and simulate rate limits; remaining adapters and all media outputs continue. Malformed/compressed malicious events are safely rejected. |
| AT-14 | Operator UI | Source-specific messages, filters, state and actionable errors are visible. Closing the browser does not interrupt media. No public mixed overlay exists. |
| AT-15 | Data security | Restart preserves permitted settings/credentials; inspection of settings, logs, UI responses and diagnostics reveals no cleartext secrets or persisted chat. |
| AT-16 | Resource soak | Meet Section 8 budgets or document measured variance and resolve release-blocking failures. Test slow readers, reconnect storms and repeated start/stop. |
| AT-17 | Clean shutdown | Explicit Exit cancels connections and workers, attempts platform cleanup, releases ports, and returns within a bounded shutdown deadline (target 10 seconds). |
| AT-18 | Policy review | Confirm Bilibili direct-client permission, YouTube presentation/attribution and OAuth/quota needs, Twitch simulcast restrictions, and dependency notices before release. |

A mocked platform adapter is not evidence of successful live integration. Mark an adapter's integration test blocked when credentials, platform review or broadcast eligibility are missing. A release advertised as supporting all three chat platforms must pass AT-10, AT-11 and AT-12 with real authorized accounts. A media-only fallback can be delivered separately but is not full acceptance of the requested product.

## 11. Implementation milestones and deliverables

| Milestone | Work | Exit criteria |
|---|---|---|
| M0: Feasibility spike | Pin gortmplib, build Windows single binary, republish H.264/AAC from OBS to test RTMP and RTMPS peers; confirm Bilibili credentials/mode and YouTube policy path | Real media interoperability, packaging and platform access evidence; no unresolved architectural blocker |
| M1: Media MVP | Authenticated input, fan-out, three destination supervisors, settings, UI state | AT-01 through AT-09 pass, including real platform media testing |
| M2: Chat adapters | YouTube gRPC, Twitch EventSub, Bilibili official protocol; normalization and source-separated console | AT-10 through AT-14 pass for each authorized platform; missing approvals tracked explicitly |
| M3: Hardening | Vault, origin checks, redaction, limits, cancellation, soak, license notices | AT-15 through AT-18 pass; no critical security or packaging issue |
| M4: Release | Portable Windows x64 executable, checksum, usage instructions, build and test documentation | Clean-machine acceptance and complete integration report |

Implementation deliverables: Go source repository, reproducible build instructions, pinned dependencies, embedded frontend and protobuf bindings, executable, checksum, embedded third-party notices, test fixtures, and a documented platform setup/credential guide. The user-facing application distribution remains one executable even if development/release documentation is published separately.

Use `CGO_ENABLED=0` for the intended Windows build where the selected dependencies support it. Example build command after frontend compilation and protobuf generation:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o multistream.exe ./cmd/multistream
```

Validate on a clean Windows environment. Do not apply executable packers simply to meet a size target if they trigger antivirus or complicate reproducibility. Code signing is recommended for public distribution; a locally built unsigned binary is acceptable for personal testing with appropriate disclosure.

## 12. Open decisions and release gates

| Gate | Decision / risk | Required resolution |
|---|---|---|
| G1 | Windows-first and browser console are assumed | Confirm with product owner; native window or other OS is a separate packaging decision |
| G2 | gortmplib is a relatively small extracted library; no live compatibility test has been performed | Pin release, complete OBS-to-three-platform proof-of-concept, verify RTMPS and media timestamp semantics |
| G3 | Bilibili official credentials and approved client-mode access are not established | Confirm eligibility, required event types, and local credential handling; block claims of Bilibili chat support until verified |
| G4 | YouTube API usage, source aggregation and public app verification are not established | Review specific own-channel private display, attribution, quota and OAuth mode; require approval/confirmation before enabling mixed chronology |
| G5 | Platform broadcast control is not included | Confirm manual dashboard start and manual stream key workflow is acceptable for MVP |
| G6 | Performance, memory and executable size targets are proposed, not measured | Record hardware/network and actual test results; revise targets explicitly where justified |
| G7 | The upstream licenses and all transitive dependencies have not been fully audited | Pin versions, complete license inventory and security review before release |

**Recommended final architecture:** Go + in-process `gortmplib` media relay + three official platform chat adapters + embedded local HTTP/SSE console + OS credential vault. The essential validation work is not developing another codec or media server, but establishing provider interoperability and permitted chat access without introducing a cloud backend.

## 13. References

Public upstream repositories and official documentation reviewed for this proposed specification on 2026-12-06. Links may change; pin dependency releases and recheck platform requirements during implementation.

- **R1** [gortmplib source repository](https://github.com/bluenviron/gortmplib) and README examples.
- **R2** [gortmplib Go package documentation](https://pkg.go.dev/github.com/bluenviron/gortmplib).
- **R3** [MediaMTX](https://github.com/bluenviron/mediamtx).
- **R4** [coder/websocket](https://github.com/coder/websocket).
- **R5** [Google API Go client](https://github.com/googleapis/google-api-go-client).
- **R6** [YouTube Streaming Live Chat gRPC guide and proto](https://developers.google.com/youtube/data/live/streaming-live-chat).
- **R7** [Google OAuth 2.0 for desktop apps](https://developers.google.com/identity/protocols/oauth2/native-app).
- **R8** [YouTube liveChatMessages.streamList](https://developers.google.com/youtube/data/reference/rest/v3/liveChatMessages/streamList).
- **R9** [Twitch OAuth flows, including PKCE](https://dev.twitch.tv/docs/authentication/getting-tokens-oauth/).
- **R10** [Twitch token validation](https://dev.twitch.tv/docs/authentication/validate-tokens/).
- **R11** [Twitch EventSub WebSocket lifecycle](https://dev.twitch.tv/docs/eventsub/handling-websocket-events/).
- **R12** [Twitch EventSub chat reference](https://dev.twitch.tv/docs/eventsub/reference/chat).
- **R13** [Bilibili Live Open Platform integration, start/heartbeat/end and FAQs](https://open-live.bilibili.com/document/eba8e2e1-847d-e908-2e5c-7a1ec7d9266f).
- **R14** [blivedm](https://github.com/xfgryujk/blivedm).
- **R15** [Bilibili Open Platform access and connection modes](https://open-live.bilibili.com/document/849b924b-b421-8586-3e5e-765a72ec3840).
- **R16** [go-keyring](https://github.com/zalando/go-keyring).
- **R17** [Wails Windows runtime dependency guidance](https://v2.wails.io/docs/guides/windows/).
- **R18** [Rust RTMP library and examples](https://github.com/kalldrexx/rust-media-libs).
- **R19** [Kappopher Go Twitch client](https://github.com/Its-donkey/kappopher).
- **R20** [JunLive](https://github.com/xinyuzjj/junlive).
- **R21** [All-Chat](https://github.com/caesarakalaeii/all-chat).
- **R22** [YouTube encoder settings and RTMPS](https://support.google.com/youtube/answer/2853702).
- **R23** [YouTube liveChatMessages.list fallback](https://developers.google.com/youtube/data/reference/rest/v3/liveChatMessages/list).
- **R24** [Twitch ingest templates, including secure URLs](https://dev.twitch.tv/docs/video-broadcast/reference/ingest).
- **R25** [Twitch Terms of Service, Simulcasting](https://www.twitch.tv/p/terms-of-service).
- **R26** [YouTube API Services Developer Policies](https://developers.google.com/youtube/terms/developer-policies).
- **R27** [YouTube Developer Policies guide](https://developers.google.com/youtube/terms/developer-policies-guide).
