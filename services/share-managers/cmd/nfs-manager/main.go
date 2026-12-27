package main

import managers "lite-nas/services/share-managers"

// main starts the unprivileged NFSv4 management process.
func main() {
	managers.RunNFS()
}
