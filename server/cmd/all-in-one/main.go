package main

import "mtsec/server/presets"

func main() {
	presets.RunUntilSignal("all-in-one")
}
