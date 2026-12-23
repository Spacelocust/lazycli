# Local parity with CI: these recipes run the exact commands CI runs.

# Lint with the repo's golangci-lint config (.golangci.yml). CI pins the same
# linter version recorded in that file.
lint:
    golangci-lint run

# Full test suite with the race detector. The race detector requires a C
# compiler; environments without one cannot execute this recipe — CI covers
# the race run on ubuntu-latest.
test:
    go test -race ./...

# Compile all packages.
build:
    go build ./...
