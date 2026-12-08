# BadPod

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/badpod-dark.svg">
  <img alt="BadPod logo" width="500" src="assets/badpod.svg">
</picture>


_BadPod_ is a container image that behaves badly on purpose when used in a Kubernetes Pod. Its goal is to provide a configuration driven way to generate various Pod errors, states, compute and memory levels, logs, etc. for multiple purposes, including:

* Research into how your K8s cluster behaves under various error conditions
* Research into how your cluster visualization tools display and report those conditions
* Research into how your autoscale settings behave under various compute and memory conditions
* Testing and validation of your K8s cluster's observiability and alerting
* Testing and validation your K8s cluster's security (asperational)

_BadPod_ can generate the following bad behaviors:
* Crash at startup
* Crash at a later time
* Consume memory
* Consume CPU
* Delay "readinness" as startup
* Become "unready" at a later time
* Delay "liveness" as startup
* Become "unlive" at a later time
* Log an error 
* Send OpenTelemetry metrics, with spikes in rate, cardinality and values

All these behaviors have multiple parameters allowing close control over when, if, and for how long any of these behaviors occur.  

# Using BadPod

_BadPod_ is available on Docker Hub and can be used in K8s yaml files, Helm charts, etc. using the image name/version `pboutros/badpod:1`. See the [BadPod Docker Hub page](https://hub.docker.com/r/pboutros/badpod) for additonal versioning information. Image tags:

- `1.2.3`: one release; never changes. Pin to this, or to the image digest, for repeatable deploys.
- `1.2` and `1`: the newest release in that minor or major line.
- `latest`: the newest release.
- `main`: the newest build from the `main` branch, not a release.
- `sha-1a2b3c4`: the build of one commit; never changes.

Releases are cut by pushing a `v1.2.3` Git tag. The dashboard image, `pboutros/badpod-dashboard`, gets the same tags.

Version 2 changed how [High Memory](#consume-memory) and [High CPU](#consume-cpu) are configured: amounts are now written in Kubernetes notation, and the `memoryUnits` and `cpuUnits` settings are gone. `pboutros/badpod:1` keeps the old format.  

A very common scenario would be to deploy BadPod as a service in a private Namespace as in [badpod.yaml](deploy/badpod/badpod.yaml). This yaml creates a Namespace called `badpod-ns`, a Configmap called `badpod-config`, and a Service with three Pods containing _BadPod_. 

## Configuration

At startup BadPod looks for a file called `/etc/config/badpod-config.json`. No default file exists and hence no default bad behavior (a feature not a bug). The `badpod-config.json` file can either be mapped into the container using a configmap as [badpod.yaml](deploy/badpod/badpod.yaml) does (the recommended way) or added in a new layer to create a new image with "hard coded" configuration. 

Here's an example of a valid `badpod-config.json` file.

    {
        "general": {
            "rootResponse": "Hello World"
        },
        "bads": {
            "startupCrash": {
                "chance": 10,
                "config": {
                    "exitCode": 22
                }
            },
            "logError": {
                "chance": 10,
                "interval": "3s",
                "badLimit": 2,
                "config": {
                    "message": "My bad message!"
                }
            }
        }
    }
    
When using the Configmap method, updating the Configmap will update all the normal bad behaviors (but not the startup ones). Such an update may take a while (sometimes a minute or more) depending on various K8s settings. 

## General Settings
### Root HTTP Response
**JSON key:** `rootResponse`  
**Type:** String or JSON  
**Description:** An HTTP GET requests against the URL path "/" will return this value. This can be used to verify the Pod, Service, etc. are running correctly.   
**Example:** 

    "general": {
        "rootResponse": {
            "badpod-is-running": true,
            "error": false
        }
    }

### Logging Level
**JSON key:** `logging.level`  
**Type:** String: `DEBUG`, `INFO`, `WARN` or `ERROR` (default `INFO`)  
**Description:** The lowest level BadPod writes to its log. It only affects the log, never what the dashboard receives. See [Logs](#logs).  
**Example:** 

    "general": {
        "logging": {
            "level": "DEBUG"
        }
    }

## Generic Bad Behavior Parameters
Each bad is one of three types, and each type accepts only the parameters it uses:

| Type | Behavior | Parameters |
|---|---|---|
| **Timed** | Every _interval_, rolls its _chance_; on a hit it misbehaves for _duration_ (a hit while already misbehaving extends it). | chance, interval, duration, chanceLimit, badLimit, config |
| **One-Shot** | Every _interval_, rolls its _chance_; on a hit it does one thing, like logging an error or crashing. | chance, interval, chanceLimit, badLimit, config |
| **Startup** | Rolls its _chance_ once, at startup; on a hit it misbehaves for _duration_. Startup Crash takes no duration. | chance, duration, config |

BadPod checks each bad's parameters when it reads `badpod-config.json`, and again whenever the file changes. If a bad has a parameter its type doesn't use (for example `duration` on `logError`), an invalid value (`"chance": 150`, `"interval": "ten"`), a missing `interval` or `duration` while its chance is above 0, `config` its bad can't use, or (for the CPU and memory bads) the container's CPU or memory usage can't be read from either cgroup v2 or cgroup v1, that bad is turned off and the problem is logged as an error. The other bads keep running. The dashboard shows the bad as **Misconfigured** with a description of the problem. Fixing the config turns it back on.

### Chance
**JSON key:** `chance`  
**Type:** int from 0 to 100  
**Description:** The chance (in %) of this bad occuring either at startup for Startup bads or on each interval for Timed and One-Shot bads. Setting this value to 0 disables the bad. 

### Interval
**JSON key:** `interval`  
**Type:** string in Go's Duration [syntax](https://pkg.go.dev/time#ParseDuration).   
**Description:** The amount of time the bad will wait between tests of the chance. That is if the _interval_ were **10s** and _chance_ were **30** then every 10 seconds the Pod has a 30% chance of executing the bad behavior.  

### Duration
**JSON key:** `duration`  
**Type:** string in Go's Duration [syntax](https://pkg.go.dev/time#ParseDuration).   
**Description:** The amount of time the bad will continue it's bad behavior once started. Only Timed and Startup bads (except Startup Crash) take a duration.  

### Chance Limit
**JSON key:** `chanceLimit`  
**Type:** int  
**Description:** The number of intervals (reguardless of the outcome of the chance test) that can occur before the bad is disabled.

### Bad Limit
**JSON key:** `badLimit`  
**Type:** int  
**Description:** The number of bad behaviors that can occur before the bad is disabled.

### Config 
**JSON key:** `config`  
**Type:** JSON, see specific bad  
**Description:** Additional configuration specific to the bad.

### Examples

    "logError": {
        "chance": 10,
        "interval": "3s",
        "badLimit": 2,
        "config": {
            "message": "My bad message!"
        }
    }

There's a 10% chance every 3 seconds that an error will be logged with the message "My bad message!" to the console. After two errors have been logged, no others will be logged. 

    "notReady": {
        "chance": 20,
        "interval": "30s",
        "duration": "10s",
        "chanceLimit": 12
    }

There's a 20% chance every 30 seconds that the readiness endpoint will start returning a 404 response code. The readiness endpoint will return to normal (200 response code) after 10 seconds. After 12 chances (30 seconds * 12 = 6 minutes) the readiness endpoint will always return a 200 response code.

    "startupCrash": {
        "chance": 10,
        "config": {
            "exitCode": 22
        }
    }

There's a 10% chance that the Pod will crash at startup, exiting with a error code of 22. 

    "notLive": {
        "chance": 50,
        "interval": "5m",
        "duration": "1m",
        "chanceLimit": 1
    }

There is a 50% chance that 5 minutes after startup the liveness endpoint will return a 404 response code for 1 minute.

## Bad Behaviors

## Crash on startup
This Bad causes an ungraceful crash at container startup  
**JSON key:** `startupCrash`  
**Type:** Startup (one-shot)  
**Parameters:** chance, config  
**Extra Config:**  
`exitCode` an integer exit code  

## Crash at runtime
This Bad causes an ungraceful crash during normal container operation  
**JSON key:** `runtimeCrash`  
**Type:** One-Shot  
**Parameters:** chance, interval, chanceLimit, badLimit, config  
**Extra Config:**  
`exitCode` an integer exit code  

## Delay readiness 
This Bad causes the readiness endpoint to return 404 for a period after container startup  
**JSON key:** `delayReady`  
**Type:** Startup  
**Parameters:** chance, duration  
**Notes:**  
`duration` indicates the amount of time before readiness endpoint begins to return 200.  
The readiness endpoint is `/probe/ready`

## Become not ready
This Bad causes the readiness endpoint to return 404  
**JSON key:** `notReady`  
**Type:** Timed  
**Parameters:** chance, interval, duration, chanceLimit, badLimit  
**Notes:**  
The readiness endpoint is `/probe/ready`

## Delay liveness 
This Bad causes the liveness endpoint to return 404 for a period after container startup  
**JSON key:** `delayLive`  
**Type:** Startup  
**Parameters:** chance, duration  
**Notes:**  
`duration` indicates the amount of time before liveness endpoint begins to return 200.  
The liveness endpoint is `/probe/live`

## Become not live
This Bad causes the liveness endpoint to return 404  
**JSON key:** `notLive`  
**Type:** Timed  
**Parameters:** chance, interval, duration, chanceLimit, badLimit  
**Notes:**  
The liveness endpoint is `/probe/live`

## Log error
This Bad causes an JSON formatted error to be logged to the console  
**JSON key:** `logError`  
**Type:** One-Shot  
**Parameters:** chance, interval, chanceLimit, badLimit, config  
**Extra Config:**  
`message`  
&nbsp;a string to return as the message value of the JSON log  
**Notes:**  
This line is BadPod's output rather than a report, so it doesn't follow the [standard log line](#logs): it is `{"level":"error","errorCount":1,"time":"…","message":"<message>"}`.

## Consume memory
This Bad consumes a fixed amount of memory  
**JSON key:** `highMemory`  
**Type:** Timed  
**Parameters:** chance, interval, duration, chanceLimit, badLimit, config  
**Extra Config:** exactly one of these **required**  
`memory`  
&nbsp;the target memory in [Kubernetes memory notation](https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/#meaning-of-memory), the same as a Pod's `resources`. For example `"40Mi"` (40 mebibytes), `"64M"` (64 megabytes) or `"1.5Gi"`.  
`percentMemoryRequest`  
&nbsp;a whole-number percent of the Pod's memory request. For example `120` means 120% of the request.  
`percentMemoryLimit`  
&nbsp;a whole-number percent of the Pod's memory limit. For example `80` means 80% of the limit.

**Notes:**   
1. The target must be between 1Mi and 10Gi, otherwise this bad is disabled and shown as Misconfigured.  
2. As in Kubernetes, a plain number is **bytes**: `"memory": 40` is 40 bytes, not 40 megabytes. Watch out for a lower-case `m`, too: `"40m"` means 0.04 bytes; megabytes are `"40M"` or `"40Mi"`. Both mistakes fall below the 1Mi minimum, so the bad is disabled with a message saying so.  
3. The percent settings need the Pod's memory request and limit passed to the Pod using the `BADPOD_MEMORY_REQUEST` and `BADPOD_MEMORY_LIMIT` environment variables. An example of how this is done appears in [badpod.yaml](deploy/badpod/badpod.yaml).  
4. Before version 2 this bad used a `memoryUnits` setting. It's no longer accepted: a config that still has it is disabled and shown as Misconfigured.

**Example**  
Once every hour there's a 50% chance BadPod allocates 80% of the memory limit for 10 minutes. 

    "highMemory": {
        "chance": 50,
        "interval": "60m",
        "duration": "10m",
        "config": {
            "percentMemoryLimit": 80
        }
    }

## Consume CPU
This Bad consumes a fixed amount of CPU  
**JSON key:** `highCpu`  
**Type:** Timed  
**Parameters:** chance, interval, duration, chanceLimit, badLimit, config  
**Extra Config:** exactly one of these **required**  
`cpu`  
&nbsp;the target CPU in [Kubernetes CPU notation](https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/#meaning-of-cpu), the same as a Pod's `resources`. For example `"250m"` (a quarter of a CPU), `"1.5"` or `2`.  
`percentCpuRequest`  
&nbsp;a whole-number percent of the Pod's CPU request. For example `120` means 120% of the request.  
`percentCpuLimit`  
&nbsp;a whole-number percent of the Pod's CPU limit. For example `30` means 30% of the limit.

**Notes**  
1. The target must be between 1m and 10 CPUs, otherwise this bad is disabled and shown as Misconfigured.  
2. As in Kubernetes, a plain number is whole CPUs: `"cpu": 2` means 2 CPUs.  
3. The percent settings need the Pod's CPU request and limit passed to the Pod using the `BADPOD_CPU_REQUEST` and `BADPOD_CPU_LIMIT` environment variables (in millicores, with `divisor: 1m`). An example of how this is done appears in [badpod.yaml](deploy/badpod/badpod.yaml).  
4. Before version 2 this bad used a `cpuUnits` setting. It's no longer accepted: a config that still has it is disabled and shown as Misconfigured.

**Example:**   
Once, 2 hours after startup, BadPod will consume 1.25 CPUs for 24 hours. 

    "highCpu": {
        "chance": 100,
        "interval": "2h",
        "duration": "24h",
        "chanceLimit": 1,
        "config": {
            "cpu": "1250m"
        }
    }

## Emit telemetry
This Bad sends generated metrics to an OpenTelemetry collector over OTLP, the way an instrumented app would. Unlike the other bads it works the whole time it's enabled: it sends **baseline** metrics while it waits, and switches to its **bad** settings (more calls, more series, different values) for each bad spell.  
**JSON key:** `emitTelemetry`  
**Type:** Timed  
**Parameters:** chance, interval, duration, chanceLimit, badLimit, config  
**Extra Config:**  
`endpoint` **required**  
&nbsp;the collector's URL, starting with `http://` or `https://`. For HTTP, `/v1/metrics` is added to its path, as with `OTEL_EXPORTER_OTLP_ENDPOINT`. For example `"http://otel-collector.observability.svc:4318"`, or port 4317 for gRPC.  
`protocol`  
&nbsp;`"http"` (the default) or `"grpc"`  
`exportInterval`  
&nbsp;how often the SDK sends what it has collected, from `"1s"` to `"10m"`. Default `"60s"`.  
`temporality`  
&nbsp;`"cumulative"` (the default) or `"delta"`. See the notes.  
`gauges` **required**  
&nbsp;a list of one or more gauges. Each gauge has these settings; only `name` is required:

| Setting | Meaning | Default |
|---|---|---|
| `name` | the metric's name, for example `app.queue.depth`. Starts with a letter; letters, digits, `_`, `.`, `/` and `-`, up to 255. Unique within the list. | |
| `ratePerSecond` | `Record` calls a second while bad, 0 to 1,000. Decimals are allowed: `0.5` is one call every 2 seconds. | 10 |
| `cardinality` | how many series while bad, 1 to 5,000 | 10 |
| `badMin`, `badMax` | the range of values while bad | 80, 100 |
| `baselineRatePerSecond` | `Record` calls a second while not bad. 0 sends nothing between spells. | 1 |
| `baselineCardinality` | how many series while not bad | 1 |
| `baselineMin`, `baselineMax` | the range of values while not bad | 10, 20 |

**Notes:**  
1. **Values** are whole numbers between -10^15 and 10^15. Each call records a value picked at random, evenly, from the current range, and **both ends are included**: a min equal to its max always records that value.  
2. **Series are words.** Each call carries one attribute, `badpod.series` (`badpod_series` in Prometheus), and each distinct value is a series. The values are English words, not numbers, so series are easy to tell apart in a demo: `badpod.series=lantern`. A cardinality of N always uses the **first N words** of a fixed list of 5,000 built into BadPod, so it's repeatable across pods, restarts and versions: cardinality 4 is always `gold`, `glitter`, `wander` and `lost`. Each call picks one of the N words at random.  
3. **Resource attributes.** Every export carries `service.name=badpod`, `k8s.pod.name`, `k8s.namespace.name`, `k8s.node.name` and `badpod.synthetic=true`, so everything this bad sends can be filtered out. They're set once for the whole export, so they add no series.  
4. **Calls aren't data points.** `ratePerSecond` is how often BadPod calls the SDK's `Record`, not what reaches the collector. For a gauge, the SDK keeps only the last value of each series and sends that once every `exportInterval`, so most calls are never sent. For example, a gauge at 100 calls a second with a cardinality of 40 and an `exportInterval` of `"5s"` makes 500 calls between exports, but each export carries at most 40 data points, one per word. Change `exportInterval` and keep the rate to see the effect.  
5. **Temporality.** With `cumulative`, a series keeps being sent with its last value after it stops being recorded. So after a bad spell, the spell's extra series stay in every export, alongside the baseline series, until a config change or a restart. That's what most apps do by default, and why a cardinality spike lingers. With `delta`, an export holds only the series recorded since the previous one, so the series count goes up for the spell and back down after it.  
6. **A config change starts afresh.** Any change to the config replaces the SDK's provider, so every series starts again. A change that arrives during a bad spell takes effect when the spell ends.  
7. **Baseline stops** when chance is set to 0, when the bad is Misconfigured, and when it reaches `badLimit` or `chanceLimit`, so BadPod never sends metrics forever. A spell that's running at that moment runs to its end first.  
8. **A failing collector isn't a misconfiguration.** If the collector can't be reached or refuses an export, BadPod logs a warning at most once a minute and keeps going. A malformed `endpoint`, on the other hand, makes the bad Misconfigured.  
9. **Data since the last export is lost** when BadPod crashes or is killed, as it would be for any app. A normal stop of the bad sends one final export.  
10. **Limits are per pod:** at most 5,000 calls a second and 20,000 series across all gauges, counted for whichever of the bad and baseline settings is higher. There's no limit on the number of gauges.  
11. **Memory.** At the limits, 5 gauges of 1,000 calls a second and 20,000 series, BadPod used about 37 MiB of memory and 33m of CPU in testing. With the example manifest's 64Mi memory limit, running Consume Memory at the same time can get the container OOM-killed.  
12. **The endpoint isn't restricted.** Any `http` or `https` URL is accepted, and the bad sends to it with no credentials. Whoever can edit the ConfigMap chooses where BadPod sends data, so protect the ConfigMap with RBAC.  
13. **`OTEL_*` environment variables are ignored.** Everything comes from this config, so a variable set for some other purpose can't redirect or change what this bad sends.

**Example**  
Every minute there's a 10% chance that both gauges switch to their bad ranges for 2 minutes, and `app.cpu.temperature` jumps to 100 calls a second across 2,000 series. In between, each gauge sends 1 call a second on one series.

    "emitTelemetry": {
        "chance": 10,
        "interval": "1m",
        "duration": "2m",
        "config": {
            "endpoint": "http://otel-collector.observability.svc:4318",
            "exportInterval": "10s",
            "gauges": [
                { "name": "app.queue.depth", "baselineMin": 0, "baselineMax": 5, "badMin": 500, "badMax": 1000 },
                { "name": "app.cpu.temperature", "ratePerSecond": 100, "cardinality": 2000, "baselineMin": 40, "baselineMax": 50, "badMin": 90, "badMax": 100 }
            ]
        }
    }

# Logs
Everything BadPod reports is an event, such as a bad starting, a config change or the HTTP server starting to listen. Each event is written to the log as one JSON line, at a level set per event type. Some events are also sent to the [dashboard](#dashboard). The log level setting never changes what the dashboard receives.

Every line has the same shape:
- `event`: the event type, the stable thing to filter or alert on
- `message`: a short fixed text, starting with the bad's name (`High CPU: started being bad`) or with `BadPod:`
- the values as separate fields, named as in the dashboard's events: `bad`, `kind`, `state`, `badCount`, `badLimit`, `chanceCount`, `chanceLimit`, `badUntil`, `configError`, `target` and so on

```json
{"level":"info","event":"bad.started","bad":"highCpu","kind":"timed","state":"bad","badCount":1,"badLimit":3,"chanceCount":4,"badUntil":"…","time":"…","message":"High CPU: started being bad"}
```

| Event | Level | Sent to the dashboard | When |
|---|---|---|---|
| `hello` | INFO | yes | BadPod started (with `pod`, `namespace`, `node`, `ip`, `version`) |
| `goodbye` | INFO | yes | BadPod is stopping (with `reason`) |
| `crashing` | WARN | yes | a crash bad is about to exit the process (with `exitCode`) |
| `bad.started`, `bad.extended`, `bad.stopped` | INFO | yes | a Timed or Startup bad started being bad, had its time extended, or stopped |
| `bad.fired` | INFO | yes | a One-Shot bad, or Crash on startup, did its thing |
| `heartbeat` | not logged | yes | every few seconds, the status of every bad |
| `bad.configured` | INFO, or DEBUG for a bad that is off | no | a bad accepted its settings |
| `bad.misconfigured` | ERROR | no | a bad rejected its settings and is off (with `configError`) |
| `bad.chance` | DEBUG | no | a bad rolled its chance (with `hit`) |
| `bad.target` | INFO | no | High CPU or High Memory worked out its target |
| `bad.note` | varies | no | something only one bad knows, such as High Memory allocating memory |
| `bads.starting`, `config.changed`, `logging.level`, `server.listening`, `http.request` | DEBUG or INFO | no | BadPod itself |

The [Log error](#log-error) bad's line is the exception: it is the bad's output, so it keeps its own format.

# Development
## Repository layout
```
cmd/badpod/                 BadPod entry point (main package)
cmd/dashboard/              Dashboard entry point
internal/badpod/            BadPod packages: bads, config, events, server
internal/dashboard/         Dashboard packages: hub (SSE), pods, k8s, server
web/dashboard/              Dashboard frontend (Svelte + Tailwind, embedded in the binary)
build/<app>/Dockerfile      One image per app (build context is the repo root)
deploy/<app>/               Kubernetes manifests and examples
configs/                    Local development configuration
scripts/                    Build and deploy helpers
assets/                     Logos and other images
```
Each app follows the same pattern: `cmd/<app>`, `internal/<app>`, `build/<app>`, `deploy/<app>`.

## Dashboard
The dashboard (`badpod-dashboard`) shows the cluster (Kubernetes version, cluster name, node count, namespace), the BadPod and dashboard versions, and one panel per BadPod pod (active, stale, crashed or terminated). Each pod panel has a card for every enabled bad, with its state (bad now, waiting or done), chance, interval, duration, config, counters and when it last fired. BadPods send events to it over HTTP when `BADPOD_DASHBOARD_URL` is set, as [badpod.yaml](deploy/badpod/badpod.yaml) does; without it they send nothing. Every heartbeat (every 10s, or every second while counters change) carries the status of all enabled bads, so a dashboard that starts or restarts late catches up within seconds. With `minikube tunnel` running, open http://localhost:8090.

Both binaries are stamped with a version at build time: `scripts/deploy.sh` and CI pass `git describe --tags --always` (for example `v1.0.2-9-g1a2b3c4-dirty`) as the `VERSION` build arg. `go run` shows `dev`. The cluster name comes from `DASHBOARD_CLUSTER_NAME` in [dashboard.yaml](deploy/dashboard/dashboard.yaml); the node count is the number of distinct nodes the BadPods report, since the dashboard has no RBAC to list nodes.

## Local development
- Build and deploy to Minikube: `scripts/deploy.sh <badpod|dashboard|all>` (Ctrl+Shift+B in VS Code deploys all). Run `minikube tunnel` to reach BadPod on `localhost:8088` and the dashboard on `localhost:8090`.
- Faster crash recovery for demos: `scripts/fast-restarts.sh [2s]` caps how long Minikube waits before restarting a crashed container (normally 10s, 20s, 40s ... up to 5 minutes). Run it again after `minikube start`, which resets it; `--reset` restores the default.
- Run BadPod locally: `go run ./cmd/badpod` from the repo root. BadPod reads `configs/badpod-config.json`.
- Run the dashboard locally: `go run ./cmd/dashboard` (port 8090, or set `DASHBOARD_PORT`). Point a local BadPod at it with `BADPOD_DASHBOARD_URL=http://localhost:8090`.
- Work on the frontend: `npm ci` then `npm run dev` in `web/dashboard` (needs Node 24) for hot reload against a running dashboard backend. `npm run build` updates the files the Go binary embeds.
- Iterate on the dashboard design: `npm run mockup` in `web/dashboard`, then open `http://localhost:5173/mockup.html`. It renders the real dashboard components (`src/lib/components`, built with [Skeleton](https://www.skeleton.dev/)) with fake data from `src/mockup/fixtures.ts`, needs no backend, and hot-reloads on save. Design changes made there apply to the real dashboard. It isn't part of the production build.

## Scanning images
CI scans every image with [Docker Scout](https://docs.docker.com/scout/) before pushing it, and fails the build if the image has any critical CVEs.

To scan the images deployed in Minikube locally:
1. Install the Scout CLI plugin into `~/.docker/cli-plugins` (Docker Desktop includes it; Docker Engine in WSL does not). See [scout-cli releases](https://github.com/docker/scout-cli/releases).
2. Create a read-only Docker Hub personal access token (Account settings → Personal access tokens), then log in once with `docker login -u <username>` and paste the token as the password. The login is saved and reused.
3. Run `scripts/scout.sh <badpod|dashboard|all>`. Extra arguments go to `docker scout cves`, for example `scripts/scout.sh all --only-severity critical,high`. In VS Code, run the "Scan images with Docker Scout" task.

# FAQ
## Why did you write this?
While working on another project I found the need to get Pods in various states of readiness and liveness, and also consume CPU and memory for the purposes of testing K8s auto-scale. The lack (as far as I could tell) of a simple tool that did this led me to concieve BadPod. 
## Why no REST API for dynamic configuration?
One word, security. By using a ConfigMap all security is kept withing the boundies of K8s RBAC. REST API would require either: 1) no security, which seems unwise given BadPod's potential to DOS a K8s Node or Cluster, or 2) full AuthZ/AuthN which is certainly out of scope for v1.
## Will more bad behaviors be added?
Yes, based on feedback from v1. Some possibilities include:
- Repeatedly call an API/URL or set of APIs/URLs
- Download or upload a large amount of data
- Create a large number of TCP/IP and/or HTTP connections
- Output various Traces and Logs using OpenTelemetry
- Attempt to call various K8s APIs
- Attempt to discover and call K8s services in the same cluster

## The current configuration setting don't allow any randomness, chaos, etc. Is that something that could be added?
While the `chance` parameter allows for some temporal variability, the plan is to eventually support ranges for almost all configuration settings where the actual value will be a random value within the range. 
