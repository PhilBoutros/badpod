# BadPod

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/badpod-dark.svg">
  <img alt="BadPod logo" width="500" src="assets/badpod.svg">
</picture>

[![Build](https://github.com/PhilBoutros/badpod/actions/workflows/docker-hub.yml/badge.svg)](https://github.com/PhilBoutros/badpod/actions/workflows/docker-hub.yml)
[![Docker Hub](https://img.shields.io/docker/v/pboutros/badpod?sort=semver&label=Docker%20Hub)](https://hub.docker.com/r/pboutros/badpod)
[![License](https://img.shields.io/github/license/PhilBoutros/badpod)](LICENSE)

_BadPod_ is a container image that misbehaves on purpose in a Kubernetes Pod. A JSON config file says what goes wrong and when: crashes, failing probes, CPU and memory use, error logs and OpenTelemetry metrics. Use it to see how your cluster, tools and alerts react, without breaking a real app.

*Author's note: I started BadPod a few years ago, pre-AI. It's been a fascinating exercise to take it up again and get it to this point with Claude. Have fun!*

> [!WARNING]
> BadPod is for test clusters. Its bads can use a node's CPU and memory, crash containers, fail probes and send metrics to any endpoint in its config. Don't run it next to workloads you care about, and protect its ConfigMap with RBAC: whoever can edit it controls what BadPod does.

## Contents
- [Why BadPod?](#why-badpod)
- [Quick start](#quick-start)
- [Images and versions](#images-and-versions)
- [Configuration](#configuration)
- [Bad Behaviors](#bad-behaviors)
- [Dashboard](#dashboard)
- [Logs](#logs)
- [FAQ](#faq)
- [Contributing](#contributing)
- [License](#license)

## Why BadPod?
- See how your cluster behaves when Pods crash, stop being ready or stop being live
- See how your cluster behaves when Pods consume various amounts of CPU and memory
- See how your cluster behaves when Pods emit high rate and high cardinality metrics
- Test how your observability behaves under these conditions
- Test how your autoscaling behaves under these conditions
- Stress your cluster in general

BadPod can:

| Behavior | JSON key | Type |
|---|---|---|
| [Crash on startup](#crash-on-startup) | `startupCrash` | Startup |
| [Crash at runtime](#crash-at-runtime) | `runtimeCrash` | One-Shot |
| [Delay readiness](#delay-readiness) | `delayReady` | Startup |
| [Become not ready](#become-not-ready) | `notReady` | Timed |
| [Delay liveness](#delay-liveness) | `delayLive` | Startup |
| [Become not live](#become-not-live) | `notLive` | Timed |
| [Log error](#log-error) | `logError` | One-Shot |
| [Consume memory](#consume-memory) | `highMemory` | Timed |
| [Consume CPU](#consume-cpu) | `highCpu` | Timed |
| [Emit telemetry](#emit-telemetry) | `emitTelemetry` | Timed |

Each behavior has parameters that control whether, when and for how long it happens.

## Quick start
You need a Kubernetes cluster you can break and `kubectl`.

Each [release](https://github.com/PhilBoutros/badpod/releases) attaches three manifests, pinned to that release's images:

| File | What it holds | When to apply it |
|---|---|---|
| `badpod.yaml` | the `badpod-ns` Namespace, a Deployment with one BadPod and a Service on port 8088 | to install, and again to upgrade |
| `badpod-config.yaml` | the example config, as the `badpod-config` ConfigMap | once, when installing |
| `dashboard.yaml` | the [dashboard](#dashboard), with a Service on port 8090 | to install the dashboard, and again to upgrade it |

Install the newest release, with the dashboard:

```sh
kubectl apply \
  -f https://github.com/PhilBoutros/badpod/releases/latest/download/badpod.yaml \
  -f https://github.com/PhilBoutros/badpod/releases/latest/download/badpod-config.yaml \
  -f https://github.com/PhilBoutros/badpod/releases/latest/download/dashboard.yaml
```

To install a particular release instead, replace `latest/download` with `download/<tag>`, for example `download/v3.1.1`.

Both Services are `ClusterIP`, so nothing is reachable from outside the cluster. To open them from your machine, port-forward each in its own terminal:

```sh
kubectl -n badpod-ns port-forward svc/badpod-service 8088
kubectl -n badpod-ns port-forward svc/badpod-dashboard 8090
```

Then BadPod is at http://localhost:8088 and the dashboard at http://localhost:8090. Don't expose the dashboard publicly: anyone who can reach it can post events to it.

Then change what BadPod does by editing its config:

```sh
kubectl -n badpod-ns edit configmap badpod-config
```

In the example config every bad has `"chance": 0`, which turns it off, except `testBad`: a harmless bad used in development that logs the container's memory use. Raise a bad's chance to turn it on. The change reaches the Pod within a minute or two (see [Configuration](#configuration)).

### Upgrading
Apply the new release's `badpod.yaml`, and `dashboard.yaml` if you use the dashboard. Don't apply `badpod-config.yaml` again: it would replace your config with the example. Check the release notes for config changes. If a release changes a setting your config uses, update your ConfigMap first and then apply `badpod.yaml`, so the new BadPod starts with a config it accepts.

### Installing with Kustomize
To change more than the config, such as the namespace, resources or image tag, use the Kustomize bases in this repo instead of the release files: [deploy/badpod](deploy/badpod), [deploy/badpod/config](deploy/badpod/config) and [deploy/dashboard](deploy/dashboard). An overlay that pins the manifests to a release and uses your own config:

```yaml
# kustomization.yaml, next to your badpod-config.json
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - https://github.com/PhilBoutros/badpod/deploy/badpod?ref=v3.1.1
  - https://github.com/PhilBoutros/badpod/deploy/badpod/config?ref=v3.1.1
  - https://github.com/PhilBoutros/badpod/deploy/dashboard?ref=v3.1.1
configMapGenerator:
  - name: badpod-config
    namespace: badpod-ns
    behavior: replace
    files:
      - badpod-config.json
```

Apply it with `kubectl apply -k .`. Since your config lives in your overlay, upgrading means changing `ref`, and your config stays as it is. Tools such as Flux and Argo CD can apply the same overlay.

The bases use the major-version image tags (`pboutros/badpod:3`), so the Pods run the newest 3.x images whatever the `ref`. To pin the exact images too, add an `images:` entry for `pboutros/badpod` and `pboutros/badpod-dashboard` whose `newTag` is the same version as `ref` without the `v`, and change both together.

## Images and versions
The images are on Docker Hub: [`pboutros/badpod`](https://hub.docker.com/r/pboutros/badpod) and [`pboutros/badpod-dashboard`](https://hub.docker.com/r/pboutros/badpod-dashboard). Both are built for `linux/amd64` and `linux/arm64` (Apple Silicon, AWS Graviton, Raspberry Pi 4 and later), and both get the same tags:

- `1.2.3`: one release; never changes. Pin to this, or to the image digest, for repeatable deploys.
- `1.2` and `1`: the newest release in that minor or major line.
- `latest`: the newest release.
- `main`: the newest build from the `main` branch, not a release.

## Configuration
At startup BadPod reads `/etc/config/badpod-config.json`, and it won't start without it. There's no built-in default, so BadPod only does what this file says. Mount the file from a ConfigMap, as the [manifests](#quick-start) do.

Here's an example of a valid `badpod-config.json` file:

```json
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
```

When the file comes from a ConfigMap, editing the ConfigMap updates the Timed and One-Shot bads while BadPod runs. Startup bads only read it at startup. Kubernetes can take a minute or more to deliver the change to the Pod.

### General Settings
#### Root HTTP Response
**JSON key:** `rootResponse`  
**Type:** String or JSON object  
**Description:** An HTTP GET request to the path `/` returns this value. Use it to check that the Pod, Service and so on are working. A string is returned as text; a JSON object is returned as JSON, with its keys in lowercase (`"badPodIsRunning"` comes back as `"badpodisrunning"`). An empty string, an array or no setting at all returns `BadPod is running!`.  
**Example:** 

    "general": {
        "rootResponse": {
            "badpod-is-running": true,
            "error": false
        }
    }

#### Logging Level
**JSON key:** `logging.level`  
**Type:** String: `DEBUG`, `INFO`, `WARN` or `ERROR` (default `INFO`)  
**Description:** The lowest level BadPod writes to its log. It only affects the log, never what the dashboard receives. See [Logs](#logs).  
**Example:** 

    "general": {
        "logging": {
            "level": "DEBUG"
        }
    }

### Generic Bad Behavior Parameters
Each bad is one of three types, and each type accepts only the parameters it uses:

| Type | Behavior | Parameters |
|---|---|---|
| **Timed** | Every _interval_, rolls its _chance_; on a hit it misbehaves for _duration_ (a hit while already misbehaving extends it). | chance, interval, duration, chanceLimit, badLimit, config |
| **One-Shot** | Every _interval_, rolls its _chance_; on a hit it does one thing, like logging an error or crashing. | chance, interval, chanceLimit, badLimit, config |
| **Startup** | Rolls its _chance_ once, at startup; on a hit it misbehaves for _duration_. Startup Crash takes no duration. | chance, duration, config |

#### Ranges
Some settings take either one value or a **range**, written as a string `"min-max"`, such as `"10s-30s"`. BadPod picks a value from the range at random, evenly, with **both ends included**, and picks again each time:

| Setting | Bads | Picked | Example |
|---|---|---|---|
| `duration` | every Timed and Startup bad | at the start of each bad spell; a hit that extends a spell picks again | `"10s-30s"` |
| `cpu` | Consume CPU | at the start of each bad spell | `"250m-1"` |
| `memory` | Consume memory | at the start of each bad spell | `"40Mi-200Mi"` |
| `exitCode` | Crash on startup, Crash at runtime | when it crashes | `"1-5"` |
| `value`, `baselineValue` | Emit telemetry | on every call, so the gauge moves around inside the range | `"500-1000"` |

Spaces around the `-` are fine, and each end can use its own unit: `"90s - 2m"`, `"500m-2"`. The first number can't be above the second. No setting takes a negative value, so `-` only ever separates the two ends. Whole-number settings (`exitCode`, `value` and `baselineValue`) take a number, `3`, or a string, `"3"` or `"1-5"`.

BadPod checks each bad's parameters when it reads `badpod-config.json`, and again whenever the file changes. If a bad has a parameter its type doesn't use (for example `duration` on `logError`), an invalid value (`"chance": 150`, `"interval": "ten"`), a missing `interval` or `duration` while its chance is above 0, `config` its bad can't use, or (for the CPU and memory bads) the container's CPU or memory usage can't be read from either cgroup v2 or cgroup v1, that bad is turned off and the problem is logged as an error. The other bads keep running. The dashboard shows the bad as **Misconfigured** with a description of the problem. Fixing the config turns it back on.

#### Chance
**JSON key:** `chance`  
**Type:** int from 0 to 100  
**Description:** The chance (in %) of this bad occurring either at startup for Startup bads or on each interval for Timed and One-Shot bads. Setting this value to 0 disables the bad. 

#### Interval
**JSON key:** `interval`  
**Type:** string in Go's Duration [syntax](https://pkg.go.dev/time#ParseDuration).   
**Description:** The amount of time the bad will wait between tests of the chance. That is if the _interval_ were **10s** and _chance_ were **30** then every 10 seconds the Pod has a 30% chance of executing the bad behavior.  

#### Duration
**JSON key:** `duration`  
**Type:** string in Go's Duration [syntax](https://pkg.go.dev/time#ParseDuration), or a [range](#ranges) of them like `"10s-30s"`.  
**Description:** How long the bad keeps misbehaving once it starts. Only Timed and Startup bads (except Startup Crash) take a duration. With a range, each spell lasts a different time.  

#### Chance Limit
**JSON key:** `chanceLimit`  
**Type:** int  
**Description:** The number of intervals (whatever the outcome of the chance roll) that can pass before the bad is disabled. 0, the default, means no limit.

#### Bad Limit
**JSON key:** `badLimit`  
**Type:** int  
**Description:** The number of times the bad can misbehave before it is disabled. 0, the default, means no limit.

#### Config
**JSON key:** `config`  
**Type:** JSON, see specific bad  
**Description:** Additional configuration specific to the bad.

#### Examples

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

There's a 10% chance that the Pod will crash at startup, exiting with error code 22. 

    "notLive": {
        "chance": 50,
        "interval": "5m",
        "duration": "1m",
        "chanceLimit": 1
    }

There is a 50% chance that 5 minutes after startup the liveness endpoint will return a 404 response code for 1 minute.

## Bad Behaviors

### Crash on startup
This Bad causes an ungraceful crash at container startup  
**JSON key:** `startupCrash`  
**Type:** Startup (one-shot)  
**Parameters:** chance, config  
**Extra Config:**

| Setting | Type | Default | Description |
|---|---|---|---|
| `exitCode` | whole number or [range](#ranges), 0 to 255 | `1` | The exit code. For example `22` or `"1-5"`. |

**Example:**  
When the container starts, there's a 25% chance it crashes, with an exit code picked from 1 to 5.

    "startupCrash": {
        "chance": 25,
        "config": {
            "exitCode": "1-5"
        }
    }

### Crash at runtime
This Bad causes an ungraceful crash during normal container operation  
**JSON key:** `runtimeCrash`  
**Type:** One-Shot  
**Parameters:** chance, interval, chanceLimit, badLimit, config  
**Extra Config:**

| Setting | Type | Default | Description |
|---|---|---|---|
| `exitCode` | whole number or [range](#ranges), 0 to 255 | `1` | The exit code. For example `22`, or `"1-5"` picked for each crash. |

**Example:**  
Every 10 minutes there's a 5% chance BadPod crashes with exit code 3.

    "runtimeCrash": {
        "chance": 5,
        "interval": "10m",
        "config": {
            "exitCode": 3
        }
    }

### Delay readiness
This Bad causes the readiness endpoint to return 404 for a period after container startup  
**JSON key:** `delayReady`  
**Type:** Startup  
**Parameters:** chance, duration  
**Notes:**  
`duration` indicates the amount of time before readiness endpoint begins to return 200.  
The readiness endpoint is `/probe/ready`

**Example:**  
When the container starts, there's a 50% chance the readiness endpoint returns 404 for between 30 seconds and 2 minutes, so the Pod takes that long to receive traffic.

    "delayReady": {
        "chance": 50,
        "duration": "30s-2m"
    }

### Become not ready
This Bad causes the readiness endpoint to return 404  
**JSON key:** `notReady`  
**Type:** Timed  
**Parameters:** chance, interval, duration, chanceLimit, badLimit  
**Notes:**  
The readiness endpoint is `/probe/ready`

**Example:**  
Every 2 minutes there's a 10% chance the readiness endpoint returns 404 for 30 seconds, which takes the Pod out of its Service until it's ready again.

    "notReady": {
        "chance": 10,
        "interval": "2m",
        "duration": "30s"
    }

### Delay liveness
This Bad causes the liveness endpoint to return 404 for a period after container startup  
**JSON key:** `delayLive`  
**Type:** Startup  
**Parameters:** chance, duration  
**Notes:**  
`duration` indicates the amount of time before liveness endpoint begins to return 200.  
The liveness endpoint is `/probe/live`

**Example:**  
When the container starts, there's a 20% chance the liveness endpoint returns 404 for 2 minutes. With the liveness probe in [badpod.yaml](deploy/badpod/badpod.yaml), which allows about 30 seconds of failures, Kubernetes restarts the container.

    "delayLive": {
        "chance": 20,
        "duration": "2m"
    }

### Become not live
This Bad causes the liveness endpoint to return 404  
**JSON key:** `notLive`  
**Type:** Timed  
**Parameters:** chance, interval, duration, chanceLimit, badLimit  
**Notes:**  
The liveness endpoint is `/probe/live`

**Example:**  
Every 5 minutes there's a 10% chance the liveness endpoint returns 404 for 1 minute, long enough for Kubernetes to restart the container with the liveness probe in [badpod.yaml](deploy/badpod/badpod.yaml).

    "notLive": {
        "chance": 10,
        "interval": "5m",
        "duration": "1m"
    }

### Log error
This Bad causes a JSON formatted error to be logged to the console  
**JSON key:** `logError`  
**Type:** One-Shot  
**Parameters:** chance, interval, chanceLimit, badLimit, config  
**Extra Config:**

| Setting | Type | Default | Description |
|---|---|---|---|
| `message` | string | `"This is BadPod's default error message"` | The `message` value of the logged JSON line |

**Notes:**  
This line is BadPod's output rather than a report, so it doesn't follow the [standard log line](#logs): it is `{"level":"error","errorCount":1,"time":"…","message":"<message>"}`.

**Example:**  
Every 30 seconds there's a 20% chance BadPod logs an error with the message "Payment service timed out", at most 10 times.

    "logError": {
        "chance": 20,
        "interval": "30s",
        "badLimit": 10,
        "config": {
            "message": "Payment service timed out"
        }
    }

### Consume memory
This Bad consumes a fixed amount of memory  
**JSON key:** `highMemory`  
**Type:** Timed  
**Parameters:** chance, interval, duration, chanceLimit, badLimit, config  
**Extra Config:** set exactly one of these.

| Setting | Type | Default | Description |
|---|---|---|---|
| `memory` | Kubernetes memory [quantity](https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/#meaning-of-memory) or [range](#ranges), 1Mi to 10Gi | | The memory to consume, written as in a Pod's `resources`. For example `"40Mi"` (40 mebibytes), `"64M"` (64 megabytes), `"1.5Gi"`, or `"40Mi-200Mi"` picked for each spell. |
| `percentMemoryRequest` | whole number, 1 or more | | A percent of the Pod's memory request. For example `120` means 120% of the request. |
| `percentMemoryLimit` | whole number, 1 or more | | A percent of the Pod's memory limit. For example `80` means 80% of the limit. |

**Notes:**  
1. The target must be between 1Mi and 10Gi, otherwise this bad is disabled and shown as Misconfigured.  
2. As in Kubernetes, a plain number is **bytes**: `"memory": 40` is 40 bytes, not 40 megabytes. Watch out for a lower-case `m`, too: `"40m"` means 0.04 bytes; megabytes are `"40M"` or `"40Mi"`. Both mistakes fall below the 1Mi minimum, so the bad is disabled with a message saying so.  
3. The percent settings need the Pod's memory request and limit passed to the Pod using the `BADPOD_MEMORY_REQUEST` and `BADPOD_MEMORY_LIMIT` environment variables. An example of how this is done appears in [badpod.yaml](deploy/badpod/badpod.yaml). The container must have that request or limit set, or the bad is disabled and shown as Misconfigured. (Without a limit, Kubernetes passes the node's whole allocatable memory instead, which BadPod won't use as a limit.)  

**Example:**  
Once every hour there's a 50% chance BadPod allocates 80% of the memory limit for 10 minutes. 

    "highMemory": {
        "chance": 50,
        "interval": "60m",
        "duration": "10m",
        "config": {
            "percentMemoryLimit": 80
        }
    }

### Consume CPU
This Bad consumes a fixed amount of CPU  
**JSON key:** `highCpu`  
**Type:** Timed  
**Parameters:** chance, interval, duration, chanceLimit, badLimit, config  
**Extra Config:** set exactly one of these.

| Setting | Type | Default | Description |
|---|---|---|---|
| `cpu` | Kubernetes CPU [quantity](https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/#meaning-of-cpu) or [range](#ranges), 1m to 10 CPUs | | The CPU to consume, written as in a Pod's `resources`. For example `"250m"` (a quarter of a CPU), `"1.5"`, `2`, or `"250m-1"` picked for each spell. |
| `percentCpuRequest` | whole number, 1 or more | | A percent of the Pod's CPU request. For example `120` means 120% of the request. |
| `percentCpuLimit` | whole number, 1 or more | | A percent of the Pod's CPU limit. For example `30` means 30% of the limit. |

**Notes:**  
1. The target must be between 1m and 10 CPUs, otherwise this bad is disabled and shown as Misconfigured.  
2. As in Kubernetes, a plain number is whole CPUs: `"cpu": 2` means 2 CPUs.  
3. The percent settings need the Pod's CPU request and limit passed to the Pod using the `BADPOD_CPU_REQUEST` and `BADPOD_CPU_LIMIT` environment variables (in millicores, with `divisor: 1m`). An example of how this is done appears in [badpod.yaml](deploy/badpod/badpod.yaml). The container must have that request or limit set, or the bad is disabled and shown as Misconfigured. (Without a limit, Kubernetes passes the node's whole allocatable CPU instead, which BadPod won't use as a limit.)  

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

### Emit telemetry
This Bad sends a generated gauge to an OpenTelemetry collector over OTLP, the way an instrumented app would. Unlike the other bads it works the whole time it's enabled: it sends **baseline** metrics while it waits, and switches to its **bad** settings (more calls, more series, different values) for each bad spell.  
**JSON key:** `emitTelemetry`  
**Type:** Timed  
**Parameters:** chance, interval, duration, chanceLimit, badLimit, config  
**Extra Config:**

| Setting | Type | Default | Description |
|---|---|---|---|
| **Collector** | | | |
| `endpoint` | string (URL) | **required** | The collector's URL, starting with `http://` or `https://`. For HTTP, `/v1/metrics` is added to its path, as with `OTEL_EXPORTER_OTLP_ENDPOINT`. For example `"http://otel-collector.observability.svc:4318"`, or port 4317 for gRPC. |
| `protocol` | `"http"` or `"grpc"` | `"http"` | |
| `exportInterval` | [duration](https://pkg.go.dev/time#ParseDuration), 1s to 10m | `"60s"` | How often the SDK sends what it has collected |
| `temporality` | `"cumulative"` or `"delta"` | `"cumulative"` | See the notes |
| **Gauge** | | | |
| `name` | string | **required** | The metric name, for example `app.queue.depth`. Starts with a letter; letters, digits, `_`, `.`, `/` and `-`; up to 255 characters. |
| `ratePerSecond` | number, 0 to 1,000 | `10` | `Record` calls a second while bad. Decimals are allowed: `0.5` is one call every 2 seconds. |
| `cardinality` | whole number, 1 to 5,000 | `4` | How many series while bad |
| `value` | whole number or [range](#ranges), 0 to 10^15 | `100` | The value recorded while bad, for example `1000` or `"500-1000"` |
| `baselineRatePerSecond` | number, 0 to 1,000 | `1` | `Record` calls a second while not bad. `0` sends nothing between spells. |
| `baselineCardinality` | whole number, 1 to 5,000 | `4` | How many series while not bad |
| `baselineValue` | whole number or [range](#ranges), 0 to 10^15 | `10` | The value recorded while not bad |

**Notes:**  
1. **Values** are whole numbers from 0 to 10^15. Every call records `value` during a bad spell and `baselineValue` otherwise; for a range, each call picks again, so the gauge moves around inside it.  
2. **Series are words.** Each call carries one attribute, `badpod.series` (`badpod_series` in Prometheus), and each distinct value is a series. The values are English words, not numbers, so series are easy to tell apart in a demo: `badpod.series=lantern`. A cardinality of N always uses the **first N words** of a fixed list of 5,000 built into BadPod, so it's repeatable across pods, restarts and versions: cardinality 4 is always `gold`, `glitter`, `wander` and `lost`. Each call picks one of the N words at random.  
3. **Resource attributes.** Every export carries `service.name=badpod`, `k8s.pod.name`, `k8s.namespace.name`, `k8s.node.name` and `badpod.synthetic=true`, so everything this bad sends can be filtered out. They're set once for the whole export, so they add no series.  
4. **Calls aren't data points.** `ratePerSecond` is how often BadPod calls the SDK's `Record`, not what reaches the collector. For a gauge, the SDK keeps only the last value of each series and sends that once every `exportInterval`, so most calls are never sent. For example, a gauge at 100 calls a second with a cardinality of 40 and an `exportInterval` of `"5s"` makes 500 calls between exports, but each export carries at most 40 data points, one per word. Change `exportInterval` and keep the rate to see the effect.  
5. **Temporality.** With `cumulative`, a series keeps being sent with its last value after it stops being recorded. So after a bad spell, the spell's extra series stay in every export, alongside the baseline series, until a config change or a restart. That's what most apps do by default, and why a cardinality spike lingers. With `delta`, an export holds only the series recorded since the previous one, so the series count goes up for the spell and back down after it.  
6. **A config change starts afresh.** Any change to the config replaces the SDK's provider, so every series starts again. A change that arrives during a bad spell takes effect when the spell ends.  
7. **Baseline stops** when chance is set to 0, when the bad is Misconfigured, and when it reaches `badLimit` or `chanceLimit`, so BadPod never sends metrics forever. A spell that's running at that moment runs to its end first.  
8. **A failing collector isn't a misconfiguration.** If the collector can't be reached or refuses an export, BadPod logs a warning at most once a minute and keeps going. A malformed `endpoint`, on the other hand, makes the bad Misconfigured.  
9. **Data since the last export is lost** when BadPod crashes or is killed, as it would be for any app. A normal stop of the bad sends one final export.  
10. **Limits:** at most 1,000 calls a second and 5,000 series, for both the bad and the baseline settings.  
11. **Memory.** At the limits, 1,000 calls a second on 5,000 series, BadPod used about 14 MiB of memory and 21m of CPU in testing. With the example manifest's 64Mi memory limit, that leaves less room for Consume Memory running at the same time.  
12. **The endpoint isn't restricted.** Any `http` or `https` URL is accepted, and the bad sends to it with no credentials. Whoever can edit the ConfigMap chooses where BadPod sends data, so protect the ConfigMap with RBAC.  
13. **`OTEL_*` environment variables are ignored.** Everything comes from this config, so a variable set for some other purpose can't redirect or change what this bad sends.

**Example:**  
Every minute there's a 10% chance that `app.queue.depth` jumps from 5 to 1,000 for 2 minutes, at 10 calls a second across 4 series. In between, it sends 5 once a second across the same 4 series.

    "emitTelemetry": {
        "chance": 10,
        "interval": "1m",
        "duration": "2m",
        "config": {
            "endpoint": "http://otel-collector.observability.svc:4318",
            "exportInterval": "10s",
            "name": "app.queue.depth",
            "baselineValue": 5,
            "value": 1000
        }
    }

## Dashboard
The dashboard (`pboutros/badpod-dashboard`) shows live what every BadPod is doing:
- the cluster: Kubernetes version, cluster name, node count and namespace
- the BadPod and dashboard versions
- one panel per BadPod Pod (active, stale, crashed or terminated), with a card for every enabled bad: its state (bad now, waiting or done), chance, interval, duration, config, counters and when it last fired

![The BadPod dashboard: one Pod's panel, with a card for each bad](assets/dashboard.png)

[dashboard.yaml](deploy/dashboard/dashboard.yaml) deploys it with a ClusterIP Service on port 8090; see the [Quick start](#quick-start) to open it. Its event endpoint has no authentication, so keep it inside the cluster. BadPods send it events over HTTP when `BADPOD_DASHBOARD_URL` is set, as [badpod.yaml](deploy/badpod/badpod.yaml) does; without it they send nothing. Every heartbeat (every 10s, or every second while counters change) carries the status of all enabled bads, so a dashboard that starts late catches up within seconds.

Its settings are environment variables:
- `DASHBOARD_CLUSTER_NAME`: the cluster name to show in the header. A Pod can't find out its cluster's name, so set it yourself; when it's empty, as in the published manifest, the header leaves it out.
- `DASHBOARD_PORT`: the port to listen on (default 8090)
- `DASHBOARD_LOG_LEVEL`: the lowest log level written

The node count is the number of distinct nodes the BadPods report, so the dashboard needs no RBAC permissions.

## Logs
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
| `bad.log` | varies | no | something only one bad knows, such as High Memory allocating memory |
| `bads.starting`, `config.changed`, `logging.level`, `server.listening`, `http.request` | DEBUG or INFO | no | BadPod itself |

The [Log error](#log-error) bad's line is the exception: it is the bad's output, so it keeps its own format.

## FAQ
### Why did you write this?
While working on another project I needed Pods in various states of readiness and liveness, and Pods that consumed CPU and memory, to test Kubernetes autoscaling. As far as I could tell there was no simple tool that did this, so I wrote BadPod.

### Why no REST API for dynamic configuration?
One word: security. With a ConfigMap, all security stays within Kubernetes RBAC. A REST API would need either no security, which seems unwise given that BadPod can take down a node, or full authentication and authorization, which is out of scope.

### Will more bad behaviors be added?
Yes. Some possibilities:
- Repeatedly call an API/URL or set of APIs/URLs
- Download or upload a large amount of data
- Create a large number of TCP/IP and/or HTTP connections
- Output various Traces and Logs using OpenTelemetry
- Attempt to call various Kubernetes APIs
- Attempt to discover and call Kubernetes services in the same cluster

## Contributing
Bug reports and ideas are welcome as [issues](https://github.com/PhilBoutros/badpod/issues). I'm not able to review pull requests right now.

## License
BadPod is licensed under the [Apache License 2.0](LICENSE).
