package main

import (
	"time"
)

func main() {
	go server()

	// give the server time to start listening
	time.Sleep(time.Second)

	go client()

	time.Sleep(time.Second * 4)
}
