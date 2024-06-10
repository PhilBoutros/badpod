# BadPod

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="resources/badpod-dark.svg">
  <img alt="BadPod logo" width="500" src="resources/badpod.svg">
</picture>


_BadPod_ is a container image that behaves badly on purpose when used in a Kubernetes Pod. Its goal is to provide a configuration driven way to generate various Pod errors, states, compute and memory levels, logs, etc. for multiple purposes, including:

* Research into how your K8s cluster behaves under various error conditions
* Research into how your cluster visualization tools display and report those conditions
* Research into how your autoscale settings behave under various compute and memory conditions
* Testing and validation of your K8s cluster's observiability and alerting
* Testing and validation your K8s cluster's security and altering (asperational)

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

All these behaviors have multiple parameters allowing close control over when, if, and for how long any of these behaviors occur.  

# Using BadPod

_BadPod_ is available on Docker Hub and can be used in K8s yaml files, Helm charts, etc. using the image name/version `pboutros/badpod:1`. See the [BadPod Docker Hub page](https://hub.docker.com/r/pboutros/badpod) for additonal versioning information.  

A very common scenario would be to deploy BadPod as a service in a private Namespace as in [badpod.yaml](badpod.yaml). This yaml creates a Namespace called `badpod-ns`, a Configmap called `badpod-config`, and a Service with three Pods containing _BadPod_. 

## Configuration

At startup BadPod looks for a file called `/etc/config/badpod-config.json`. No default file exists and hence no default bad behavior (a feature not a bug). The `badpod-config.json` file can either be mapped into the container using a configmap as [badpod.yaml](badpod.yaml) does (the recommended way) or added in a new layer to create a new image with "hard coded" configuration. 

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

## Generic Bad Behavior Parameters
### Chance
**JSON key:** `chance`  
**Type:** int from 0 to 100  
**Description:** The chance (in %) of this bad occuring either at startup for the startup type or on the interval for the normal type. Setting this value to 0 disables the bad. 

### Interval
**JSON key:** `interval`  
**Type:** string in Go's Duration [syntax](https://pkg.go.dev/maze.io/x/duration#ParseDuration).   
**Description:** The amount of time the bad will wait between tests of the chance. That is if the _interval_ were **10s** and _chance_ were **30** then every 10 seconds the Pod has a 30% chance of executing the bad behavior.  
**Note:** Despite the documentation sited above, d (day), w (week), and y (year) sufixes are not supported.

### Duration
**JSON key:** `duration`  
**Type:** string in Go's Duration [syntax](https://pkg.go.dev/maze.io/x/duration#ParseDuration).   
**Description:** The amount of time the bad will continue it's bad behavior once started. Duration is not applicable to all bads.  
**Note:** Despite the documentation sited above, d (day), w (week), and y (year) sufixes are not supported.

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
**Type:** Startup  
**Parameters:** chance, config  
**Extra Config:**  
`exitCode` an integer exit code used when calling `os.Exit()`

## Crash at runtime
This Bad causes an ungraceful crash during normal container operation  
**JSON key:** `runtimeCrash`  
**Type:** Normal  
**Parameters:** chance, interval, chanceLimit, config  
**Extra Config:**  
`exitCode` an integer exit code used when calling `os.Exit()`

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
**Type:** Normal  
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
**Type:** Normal  
**Parameters:** chance, interval, duration, chanceLimit, badLimit  
**Notes:**  
The liveness endpoint is `/probe/live`

## Log error
This Bad causes an JSON formatted error to be logged to the console  
**JSON key:** `logError`  
**Type:** Normal  
**Parameters:** chance, interval, duration, chanceLimit, badLimit, config  
**Extra Config:**  
`message` a string to return as the message value of the JSON log 

## Consume memory
This Bad consumes a fixed amount of memory  
**JSON key:** `highMemory`  
**Type:** Normal  
**Parameters:** chance, interval, duration, chanceLimit, badLimit, config  
**Extra Config:**  
`memory` an integer memory size that depends on memoryUnits **required**  
`memoryUnits` one of:  
- "MB" meaning `memory` * 1000<sup>2</sup> bytes **default**
- "%R" meaning a percent of the Pod's memory request
- "%L" meaning a percent of the Pod's memory limit  

**Notes:**   
Using a `memoryUnits` value of "%L" or "%R" requires the Pod's memory request and limit values be passed to the Pod using `BADPOD_MEMORY_REQUEST` and `BADPOD_MEMORY_LIMIT` environment variables. An example of how this is done appears in [badpod.yaml](badpod.yaml). I could find no way for a Pod to directly access it's memory request and limit values.  
**Example**  
Once every hour there's a 50% chance BadPod allocates 80% of the memory limit for 10 minutes. 

    "highMemory": {
        "chance": 50,
        "interval": "60m",
        "duration": "10m",
        "config": {
            "memory": 80
            "memoryUnits": "%L"
        }
    }

## Consume CPU
This Bad consumes a fixed amount of CPU  
**JSON key:** `highCpu`  
**Type:** Normal  
**Parameters:** chance, interval, duration, chanceLimit, badLimit, config  
**Extra Config:**  
`cpu` an amount of CPU dependent on the value of `cpuUnits` **required**  
`cpuUnits` one of:
- "C" where `cpu` is the number of CPUs, that is a `cpu` value of 0.5 means half a CPU **default**
- "M" where `cpu` is the number of millicores, that is a `cpu` value of 250 means a quarter of a CPU
- "%R" where `cpu` is a percent of the Pod's CPU request
- "%L" where `cpu` is a percent of the Pod's CPU limit

**Example:**   
Once, 2 hours after startup, BadPod will consume 1.25 of a CPU for 24 hours. 

    "highCpu": {
        "chance": 100,
        "interval": "2h",
        "duration": "24h",
        "chanceLimit": 1,
        "config": {
            "cpu": 1250
        }
    }
**Warning**
Due to how GOMAXPROCS is set in containers (based on the K8s Node's CPU count, not the CPU limit of the Pod), setting `cpu` to a high value, up to and including all the CPU resources on the K8s Node, could temporarily starve other Pods and potentially bring down the Node. There may be angument for restricting `cpu` to the Pod's CPU limit but in the interest of allowing BadPod to be bad this is not the case in v1.

# FAQ
## Why did you write this?
While working on another project I found the need to get Pods in various states of readiness and liveness, and also consume CPU and memory for the purposes of testing K8s auto-scale. The lack (as far as I could tell) of a simple tool that did this led me to concieve BadPod. 
## Why no REST API for dynamic configuration?
One word, security. By using a ConfigMap all security is kept withing the boundies of K8s RBAC. REST API would require either: 1) no security, which seems unwise given BadPod's potential to DOS a K8s Node or Cluster, or 2) full AuthZ/AuthN which is certainly out of scope for v1.
## Will more bad behaviors be added?
Yes, based on feedback from v1.
## The current configuration setting don't allow any randomness, chaos, etc. Is that something that could be added?
While the `chance` parameter allows for some temporal variability, the plan is to eventually support ranges for almost all configuration settings where the actual value will be a random value within the range. 
