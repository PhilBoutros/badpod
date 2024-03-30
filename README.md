# BadPod

<img src="resources/badpod.svg" alt="BadPod logo" width="500"/>


_BadPod_ is a container image that behaves badly on purpose when used in a Kubernetes Pod. Its goal is to provide a configuration driven way to generate various Pod errors, states, compute and memory levels, logs, etc. for multiple purposes, including:

* Research into how your K8s cluster behaves under various error conditions
* Research into how your cluster visualization tools display and report those conditions
* Research into how your autoscale settings behave under various compute and memory conditions
* Testing and validation of your K8s cluster's observiability and alerting
* Testing and validation your K8s cluster's security and altering (asperational)

_BadPod_ can generate the following bad behaviors (called Bads from here on):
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

A very common scenario would be to deply BadPod as a service as in [badpod.yaml](badpod.yaml). This yaml assumes that a namespace called `badpod-ns` has already been created and a configmap named `badpod-config` exists. 



## Configuration




## Parameters

### Chance
**JSON key:** `chance`  
**Type:** int from 0 to 100  
**Description:** The chance (in %) of this bad occuring either at startup for the startup type or on the interval for the normal type. Setting this value to 0 disables the bad. 

### Interval
**JSON key:** `interval`  
**Type:** string in Go's Duration [syntax](https://pkg.go.dev/maze.io/x/duration#ParseDuration).   
**Description:** The amount of time the bad will wait between tests of the chance. That is if the _interval_ were **10s** and _chance_ were **30** then every 10 seconds the Pod has a 30% chance of executing the bad behavior.  

### Duration
**JSON key:** `duration`  
**Type:** string in Go's Duration [syntax](https://pkg.go.dev/maze.io/x/duration#ParseDuration).   
**Description:** The amount of time the bad will continue it's bad behavior once started. Duration is not applicable to all bads.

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
**Type:** JSON, see specific bad's description
Additional configuration specific to the bad.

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
**JSON key:** `startupCrash`  
**Type:** Startup  
**Parameters:** chance, config  
**Extra Config:**  
`exitCode` an integer exit code used when calling `os.Exit()`

## Crash at runtime
**JSON key:** `runtimeCrash`  
**Type:** Normal  
**Parameters:** chance, interval, chanceLimit, config  
**Extra Config:**  
`exitCode` an integer exit code used when calling `os.Exit()`

## Delay readiness 
**JSON key:** `delayReady`  
**Type:** Startup  
**Parameters:** chance, duration
**Notes:** `duration` indicates the amount of time before readiness endpoint begins to return 200.




