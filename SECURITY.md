# Security policy

## Supported versions
Only the newest major version (currently 3.x) gets security fixes. Fixes ship as a new release; upgrade by applying its manifests, as the [README](README.md#upgrading) describes.

## Reporting a vulnerability
Please report vulnerabilities privately, through [GitHub's private vulnerability reporting](https://github.com/PhilBoutros/badpod/security/advisories/new), not in a public issue. Include the version, what you did and what happened. You should get a reply within a week.

BadPod misbehaves on purpose: crashing, failing its probes and using CPU and memory is what it's for, so none of those is a vulnerability in itself. Something that lets a bad reach beyond its own container, or lets someone without access to its config change what it does, is.
