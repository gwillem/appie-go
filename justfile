test:
    go test -timeout 5s ./...

integration-test:
    go test -tags integration -count=1 -v ./...

# Release the given version (such as v0.1.0), or else bump the patch version
release version="": test
    #!/usr/bin/env bash
    set -euo pipefail

    git fetch -q --tags origin main
    if [[ -n "$(git status --porcelain)" || "$(git rev-parse HEAD)" != "$(git rev-parse origin/main)" ]]; then
        echo "Release from a clean checkout of origin/main" >&2
        exit 1
    fi

    latest=$(git describe --tags --abbrev=0 2>/dev/null || echo "v0.0.0")
    IFS='.' read -r major minor patch <<< "${latest#v}"
    next="{{version}}"
    next="${next:-v${major}.${minor}.$((patch + 1))}"
    if [[ ! "${next}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
        echo "Invalid version ${next}, use vX.Y.Z" >&2
        exit 1
    fi
    echo "Releasing ${next} (was ${latest})"

    # Build binaries
    targets=("darwin/arm64" "linux/amd64" "linux/arm64")
    artifacts=()
    for target in "${targets[@]}"; do
        os="${target%/*}"
        arch="${target#*/}"
        out="dist/appie-${os}-${arch}"
        echo "Building ${os}/${arch}..."
        GOOS="${os}" GOARCH="${arch}" go build -ldflags="-s -w -X main.version=${next}" -o "${out}" ./cmd/appie
        artifacts+=("${out}")
    done

    # Tag and release
    git tag "${next}"
    git push origin "${next}"
    gh release create "${next}" "${artifacts[@]}" --generate-notes
