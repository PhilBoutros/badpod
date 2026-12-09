// One Lucide icon per bad, by the bad's JSON key (BadInfo.name). Each icon is
// imported on its own, so only these end up in the build.
import type { Component } from 'svelte'
import Activity from '@lucide/svelte/icons/activity'
import Ban from '@lucide/svelte/icons/ban'
import Bomb from '@lucide/svelte/icons/bomb'
import Cpu from '@lucide/svelte/icons/cpu'
import FileExclamationPoint from '@lucide/svelte/icons/file-exclamation-point'
import FlaskConical from '@lucide/svelte/icons/flask-conical'
import HeartOff from '@lucide/svelte/icons/heart-off'
import Hourglass from '@lucide/svelte/icons/hourglass'
import MemoryStick from '@lucide/svelte/icons/memory-stick'
import Skull from '@lucide/svelte/icons/skull'
import Timer from '@lucide/svelte/icons/timer'
import Zap from '@lucide/svelte/icons/zap'

const icons: Record<string, Component<any>> = {
  startupCrash: Bomb, // blows up at startup
  runtimeCrash: Skull, // dies while running
  delayReady: Hourglass, // not ready yet
  notReady: Ban, // turns traffic away
  delayLive: Timer, // liveness held off for a while
  notLive: HeartOff, // liveness fails
  logError: FileExclamationPoint, // an error written to the log
  highMemory: MemoryStick,
  highCpu: Cpu,
  emitTelemetry: Activity, // a metrics line
  testBad: FlaskConical, // an experiment
}

// badIcon returns the bad's icon, or a generic one for a bad this dashboard
// doesn't know yet (a newer BadPod, say).
export function badIcon(name: string): Component<any> {
  return icons[name] ?? Zap
}
