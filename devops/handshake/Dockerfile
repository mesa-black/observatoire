# handshake: one static Go binary on an empty image. Built on the runner's own
# platform and cross-compiled for the target (no emulation), tested before it
# is built: an image that cannot tell the hybrid from X25519 is never pushed.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod *.go ./
RUN go vet ./... && go test ./...
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /handshake .

FROM scratch
COPY --from=build /handshake /handshake
USER 65532:65532
EXPOSE 8443
ENTRYPOINT ["/handshake"]
