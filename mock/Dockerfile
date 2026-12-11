FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go openapi.yaml docs.html ./
COPY fixtures ./fixtures
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/mock .

# busybox wget is a static binary; the compose healthcheck uses it.
FROM busybox:1.37-musl AS probe

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/mock /mock
COPY --from=probe /bin/wget /wget
USER nonroot:nonroot
EXPOSE 8091
ENTRYPOINT ["/mock"]
