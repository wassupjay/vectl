# vectl — custom voice commands for your Vector robot, zero code

Drop a YAML file, run `vectl sync`, say the phrase. Your [wire-pod](https://github.com/kercre123/wire-pod)-powered
Vector runs your custom routine — speech, movement, eye colors, animations, built-in behaviors.

```yaml
# ~/vectl/routines/hi-five.yaml
description: Gives you a hi-five
utterances:
  - give me a hi five
  - hi five
steps:
  - say: "Up top!"
  - lift: up
  - wait: 800ms
  - lift: down
  - say: "Nice!"
```

> "Hey Vector… give me a hi five" 🤖✋

No Go compiler, no plugin builds, no wire-pod restarts. One binary.

## Quickstart (3 steps)

1. **Download** the archive for your OS from [Releases](../../releases), extract it, and move the
   `vectl` binary somewhere permanent (not Downloads — wire-pod calls this exact path for voice commands):
   ```sh
   tar xzf vectl-darwin-arm64.tar.gz        # extracts to vectl-darwin-arm64/
   mkdir -p ~/vectl/bin && mv vectl-darwin-arm64/vectl ~/vectl/bin/
   cd ~/vectl/bin
   # macOS only — clear the download quarantine if it was applied:
   xattr -d com.apple.quarantine vectl 2>/dev/null || true
   ```
2. **Setup** (with the wire-pod app running and your robot paired):
   ```sh
   ./vectl setup
   ```
   Finds wire-pod, your robot, detects optional dev features, and seeds three example routines.
3. **Register voice commands**:
   ```sh
   ./vectl sync
   ```
   Done. Say *"Hey Vector, give me a hi five"*.

## Requirements

- A Vector robot set up with **wire-pod** (any firmware — stock, dev-unlocked, or WireOS)
- The machine running vectl must reach wire-pod (usually the same computer)
- Optional: WireOS / dev-unlocked robots unlock extra steps — named animations, rainbow eyes,
  speech pitch/speed. `vectl setup` detects this automatically.

## Commands

| Command | What it does |
|---|---|
| `vectl setup` | auto-discover wire-pod + robot, write config, seed examples |
| `vectl new NAME` | scaffold a routine (`--template hi-five\|spin\|greet`) |
| `vectl list` | routines with sync + dev status |
| `vectl test NAME` | run with step-by-step log (`--dry-run` to validate only) |
| `vectl run NAME` | run a routine |
| `vectl sync` | register/update voice commands (`--prune` removes deleted ones) |
| `vectl ui` | web editor at http://localhost:8990 — edit, run, watch live logs |
| `vectl doctor` | connectivity + config health checks |

## Routine format

One YAML file = one routine = one shareable unit. Steps run in order:

| Step | Example | Notes |
|---|---|---|
| `say` | `- say: "Hello!"` | speech (blocks until finished) |
| `wait` | `- wait: 800ms` | pause |
| `spin` | `- spin: {dir: left, speed: 200, for: 2s}` | `- spin: left` also works |
| `drive` | `- drive: {left: 100, right: 100, for: 1s}` | wheel speeds in mm/s |
| `lift` / `head` | `- lift: up` | or `{speed: 1.5, for: 300ms}` |
| `eyes` | `- eyes: purple` | named color, `{hue: .5, sat: .9}`, or `rainbow`* |
| `behavior` | `- behavior: fistbump` | built-ins: dance, fistbump, hello, come, trick, wheelie, charger, sleep — or any `intent_*` |
| `animation`* | `- animation: anim_greeting_hello_01` | any of Vector's ~1000 named animations |
| `tts`* | `- tts: {speed: 1.5, pitch: 0.3}` | voice speed/pitch for following `say` steps |
| `parallel` | list of steps | run steps at the same time |

\* needs a WireOS / dev-unlocked robot.

## Sharing routines

A routine is a single YAML file — share it anywhere, drop it in `~/vectl/routines/`, run
`vectl sync`. Browse and PR community routines in [`routines/`](routines/).

## How it works

- wire-pod exposes a local REST API for robot control (`/api-sdk/`) and custom voice intents (`/api/`).
- `vectl sync` registers each routine's utterances as a wire-pod custom intent whose `exec` hook
  calls `vectl run --detach <name>` — so wire-pod's speech matching triggers your routine directly.
  vectl only manages intents prefixed `vectl:`; your other custom intents are never touched.
- On WireOS/dev robots, dev-only steps talk to the robot's diagnostic webserver (port 8888).

## Building from source

```sh
go build ./cmd/vectl
```

Go 1.22+, single external dependency (`gopkg.in/yaml.v3`).

## Development

Package map:

| Package | Responsibility |
|---|---|
| `cmd/vectl` | entrypoint; version via `-ldflags "-X main.version=..."` |
| `internal/cli` | stdlib-flag subcommands (setup, new, list, test, run, sync, ui, doctor); exit codes 0 ok / 1 config / 2 connectivity / 3 validation / 4 step failure |
| `internal/config` | `config.yaml` in the OS user config dir |
| `internal/wirepod` | wire-pod client: `/api-sdk/` robot control + `/api/` custom-intent CRUD |
| `internal/devbot` | robot dev webserver (port 8888): console vars/funcs, animations |
| `internal/routine` | YAML schema + validation + embedded templates; step sugar lives in `Step.UnmarshalYAML` |
| `internal/engine` | step execution, behavior-control lifecycle, `EventSink` progress events |
| `internal/webui` | embedded web editor + SSE run streaming |

API quirks the clients already handle (do not "simplify" these away):
- Robot `/consolefunccall` requires `func=` **before** `args=` in the form body; alphabetically-sorted
  encoders make the server drop the connection. Bodies are built manually.
- Robot port 8888 needs `Accept-Encoding: identity` and benefits from retries while the robot is busy.
- wire-pod `say_text` blocks until speech finishes — it uses a 60s timeout client; other calls use 3s.
- wire-pod returns HTTP 400 ("you must create an intent first") for an empty custom-intent list.
- `cloud_intent` behaviors only fire when SDK behavior control is not held; the engine releases,
  fires, waits, and re-assumes around `behavior` steps.

Releases: push a `v*` tag — CI cross-compiles Mac (arm64/amd64), Windows, Linux (amd64/arm64/armv7)
and publishes archives + checksums automatically.

## License

MIT
