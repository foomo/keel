// Skip is an example service demonstrating the skip middleware with request URI
// blacklist and whitelist skippers.
//
// Run it with `go run ./examples/middlewares/skip`, then compare
// `curl localhost:8080/skip`, which skips the middleware and prints OK, with
// `curl localhost:8080/`, which runs the middleware and prints 404. The whitelist
// service on localhost:8081 behaves the same.
package main
