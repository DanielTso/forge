# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.27 AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=none

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build \
    -ldflags "-s -w -X github.com/DanielTso/forge/cmd.version=${VERSION} -X github.com/DanielTso/forge/cmd.commit=${COMMIT}" \
    -o /out/forge .

FROM alpine:3.24
RUN apk add --no-cache git ca-certificates
COPY --from=build /out/forge /usr/local/bin/forge
WORKDIR /work
USER 65534:65534
ENTRYPOINT ["forge"]
