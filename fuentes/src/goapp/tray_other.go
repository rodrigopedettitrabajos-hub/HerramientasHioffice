//go:build !windows

package main

const hayBandeja = false

func startTray(string)     {}
func stopTray()            {}
func avisarVersion(string) {}
