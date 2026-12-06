FROM mcr.microsoft.com/devcontainers/go:2.3.7-1.27-bookworm@sha256:57d71ff964ee9ece1e8158b7379a5a0922f9a709a5aa2109115f7546be430bd7

USER root
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
       ca-certificates curl git jq sqlite3 procps util-linux libcap2-bin \
       build-essential pkg-config strace sudo \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /go/pkg/mod /home/vscode/.cache/go-build /workspaces/TaskOS \
    && chown vscode:vscode /go /go/pkg /go/pkg/mod /home/vscode/.cache /home/vscode/.cache/go-build /workspaces/TaskOS

ENV GOTOOLCHAIN=local \
    GOPROXY=https://proxy.golang.org,direct \
    GOCACHE=/home/vscode/.cache/go-build \
    GOMODCACHE=/go/pkg/mod

COPY --chown=vscode:vscode go.mod go.sum /tmp/taskos-module-cache/
USER vscode
RUN cd /tmp/taskos-module-cache && go mod download \
    && rm -rf /tmp/taskos-module-cache

WORKDIR /workspaces/TaskOS
