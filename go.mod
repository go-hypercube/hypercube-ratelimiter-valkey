module github.com/go-hypercube/hypercube-ratelimiter-valkey

go 1.27.3

require (
	github.com/go-hypercube/go-hypercube v0.0.0-20261230021522-fd51b11efdfc
	github.com/valkey-io/valkey-go v1.0.77
)

require golang.org/x/sys v0.49.0 // indirect

replace github.com/go-hypercube/go-hypercube => ../go-hypercube
