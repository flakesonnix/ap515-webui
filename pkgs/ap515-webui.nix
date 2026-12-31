{
  lib,
  stdenv,
  go,
}:
stdenv.mkDerivation (finalAttrs: {
  pname = "ap515-webui";
  version = "0.1.0";
  src = ./..;

  nativeBuildInputs = [go];

  # Deliberately uses stdenv + the Go toolchain instead of buildGoModule:
  # this project is pure Go standard library with zero module dependencies,
  # so there are no sources to vendor, no vendorHash to maintain, and no
  # network access is needed to build. Tests are likewise stdlib-only.
  checkPhase = ''
    export HOME="$TMPDIR"
    export GOCACHE="$TMPDIR/gocache" GOPATH="$TMPDIR/gopath"
    export CGO_ENABLED=0
    go vet ./...
    go test ./...
  '';

  buildPhase = ''
    export HOME="$TMPDIR"
    export GOCACHE="$TMPDIR/gocache" GOPATH="$TMPDIR/gopath"
    export CGO_ENABLED=0
    go build -trimpath -ldflags "-s -w -X github.com/flakesonnix/ap515-webui/internal/server.Version=${finalAttrs.version}" -o ap515-webui ./cmd/ap515-webui
  '';

  installPhase = ''
    install -Dm755 ap515-webui "$out/bin/ap515-webui"
  '';

  meta = {
    description = "Custom WebUI for the Aruba AP515 (Instant) access point";
    license = lib.licenses.mit;
    mainProgram = "ap515-webui";
  };
})
