package main

import "mtsec/server/presets"

func main() {
	presets.RunUntilSignal("edge-hub")
}
