# consultant

[![Go reference](https://pkg.go.dev/badge/github.com/myENA/consultant/v2.svg)](https://pkg.go.dev/github.com/myENA/consultant/v2)

Go helpers for [HashiCorp Consul]: discover and register services, read key/value
data, and manage sessions, leader elections, and watches.

## Installation

Use the Go version specified in [go.mod](go.mod) or newer. From your Go module:

```sh
go get github.com/myENA/consultant/v2
```

## Quick start

[`NewDefaultClient`] uses the Consul API client's defaults. It targets
`127.0.0.1:8500` by default and respects `CONSUL_HTTP_ADDR` and
`CONSUL_HTTP_TOKEN` when set. To configure the client directly, pass an
`*api.Config` to [`NewClient`].

With a Consul agent running and a `web` service registered, this example prints
the URL of an instance with passing health checks. The lookup returns an error
if no instance matches.

```go
package main

import (
	"fmt"
	"log"

	"github.com/myENA/consultant/v2"
)

func main() {
	client, err := consultant.NewDefaultClient()
	if err != nil {
		log.Fatal(err)
	}

	endpoint, err := client.BuildServiceURL("http", "web", "", true, nil)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(endpoint)
}
```

## API overview

### Services and key/value data

[`Client`] embeds the Consul API client, so its original methods remain
available. It adds helpers for common operations:

- **Find a service:** `PickService` returns a nil entry when nothing matches;
  `EnsureService` returns an error. `ServiceByTags` supports all, any, exact,
  and exclusion matching.
- **Register a service:** `SimpleServiceRegister` accepts a
  `SimpleServiceRegistration` and returns the registered service ID.
- **Read a required KV entry:** `EnsureKey` returns the raw KV pair.
  `EnsureKeyString` returns the value as text, and `EnsureKeyJSON` decodes it
  into a destination you provide.

### Managed resources

- [`ManagedService`] maintains a service registration and can restore it if it
  is removed.
- [`ManagedSession`] creates and renews a Consul session.
- [`Candidate`] uses a Consul session to acquire a lock on a dedicated KV key
  for leader election.

All three publish lifecycle events through [`Notifier`].

### Watches

The [watch helpers](watch.go) build plans for KV keys and prefixes, services,
nodes, health checks, events, and Connect resources. Most `Client` watch
methods reuse the client's token and datacenter. The caller runs and stops the
plan. For hash-based watches, use a hybrid handler such as
`WatchAgentServiceHybridHandler`.

## Demo

With a local Consul agent running, run this from the repository root:

```sh
go run ./demo
```

The [demo](demo/main.go) registers a managed service, updates its TTL health
check, and deregisters the service when stopped with `Ctrl+C`.

## Testing

### Without a Consul executable

Run the HTTP-backed client helper tests and the watch plan tests:

```sh
go test ./... -run '^(TestClient_Ensure(KeyHelpers|Service)|TestWatch.*)$'
```

### Full suite

[Install Consul] and put `consul` on your `PATH`. The integration tests launch
their own temporary agents; you do not need to start one. If your shell points
to a remote Consul cluster, clear those client settings before running the
suite.

```sh
go test -cover ./...
```

On Windows, you can run the full suite in WSL with the Linux Consul binary.

[HashiCorp Consul]: https://developer.hashicorp.com/consul
[Install Consul]: https://developer.hashicorp.com/consul/install
[`NewDefaultClient`]: https://pkg.go.dev/github.com/myENA/consultant/v2#NewDefaultClient
[`NewClient`]: https://pkg.go.dev/github.com/myENA/consultant/v2#NewClient
[`Client`]: https://pkg.go.dev/github.com/myENA/consultant/v2#Client
[`ManagedService`]: https://pkg.go.dev/github.com/myENA/consultant/v2#ManagedService
[`ManagedSession`]: https://pkg.go.dev/github.com/myENA/consultant/v2#ManagedSession
[`Candidate`]: https://pkg.go.dev/github.com/myENA/consultant/v2#Candidate
[`Notifier`]: https://pkg.go.dev/github.com/myENA/consultant/v2#Notifier
