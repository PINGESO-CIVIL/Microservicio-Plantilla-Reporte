FROM golang:1.26.12-alpine3.24@sha256:331a6c8bb44067c328e5bf9b1dece056b1583432ece8f14fd160166c12fc98ef AS build
RUN CGO_ENABLED=0 GOBIN=/out go install github.com/tianon/gosu@1.20

FROM postgres:16-alpine
RUN apk upgrade --no-cache
COPY --from=build /out/gosu /usr/local/bin/gosu
