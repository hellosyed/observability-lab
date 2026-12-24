FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
# Two packages at a time keeps the build small enough for a Docker VM with little memory.
RUN CGO_ENABLED=0 go build -p 2 -trimpath -ldflags="-s -w" -o /demo .

FROM scratch
COPY --from=build /demo /demo
USER 10001:10001
ENTRYPOINT ["/demo"]
