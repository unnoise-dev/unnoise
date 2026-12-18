//go:build race

package main

// raceEnabled skips wall-clock limits: the race detector slows code about 5x.
const raceEnabled = true
