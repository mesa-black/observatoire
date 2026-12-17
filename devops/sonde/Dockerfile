# sonde: one static Go binary on an empty image, with the certificate
# authorities it checks the probed sites against (from the build stage's
# Alpine). Built on the runner's own platform and cross-compiled for the
# target, tested before it is built.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod *.go ./
COPY testdata/ testdata/
RUN go vet ./... && go test ./...
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /sonde .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /sonde /sonde
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/sonde"]
