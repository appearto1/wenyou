package main

import "mtsec/server/presets"

func main() {
	presets.RunUntilSignal("gateway")
}
