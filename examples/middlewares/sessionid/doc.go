// Sessionid is an example service demonstrating the session ID middleware with a
// custom cookie, time provider and domain provider.
//
// Run it with `go run ./examples/middlewares/sessionid`, then try
// `curl -i -H 'Host: foo.com' localhost:8080`. Hosts the domain provider does not allow,
// such as localhost, are answered with 500.
package main
