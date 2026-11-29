.PHONY: test test-mutation tools

test:
	go vet ./...
	go test ./... -cover

# Fails if any covered mutant survives. The default timeout is derived from the
# (often cached, near-instant) coverage run and causes spurious timeouts.
test-mutation:
	gremlins unleash --threshold-efficacy 100 --timeout-coefficient 10

tools:
	go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.6.0
