.PHONY: test test-mutation tools

test:
	go vet ./...
	go test ./... -cover

# Fails below 97% efficacy. The timeout coefficient is raised because the
# default timeout derives from the (often cached, near-instant) coverage run
# and causes spurious timeouts.
test-mutation:
	gremlins unleash --threshold-efficacy 97 --timeout-coefficient 10

tools:
	go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.6.0
