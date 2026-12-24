package main

import "time"

// nodeVersionNow is this machine's Node version; tests replace it.
var nodeVersionNow = nodeVersion

// progressEvery is how often a long step says it's still running.
var progressEvery = 30 * time.Second

// managerInstall is how to install tool (pnpm or yarn) so it works on Node node.
func managerInstall(tool, node, field string) string { return "" }

// stepOutAs runs a step of p shown as label.
func stepOutAs(p *upPart, label, cmd string) (string, error) { return stepOut(p, cmd) }
