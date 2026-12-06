# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183

# The api image: the Go binary only. The Vue app is built and served apart.
# Base images are pinned by their multi-platform index digest.

FROM golang:1.27.4-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34 AS build

WORKDIR /src

# Modules first, so a source change does not refetch them.
COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ cmd/
COPY internal/ internal/

RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/fintrack ./cmd/fintrack

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS api

COPY --from=build /out/fintrack /usr/local/bin/fintrack

# 8080 is the API. 8081 is the admin listener with health and metrics.
EXPOSE 8080
EXPOSE 8081

USER 65532:65532

ENTRYPOINT ["/usr/local/bin/fintrack"]
