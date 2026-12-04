# The build context is the repository root: this backend is one module next to
# core and libs, and go resolves them through the replace directives.
FROM golang:1.27-alpine AS dev
WORKDIR /src
RUN apk add --no-cache git git-daemon
RUN go install github.com/air-verse/air@latest
ENV GOWORK=off
COPY backend-core ./backend-core
COPY backend-libs ./backend-libs
COPY backend-private/go.mod backend-private/go.sum ./backend-private/
WORKDIR /src/backend-private
RUN go mod download
CMD ["air"]

FROM golang:1.27-alpine AS build
WORKDIR /src
ENV GOWORK=off
COPY backend-core ./backend-core
COPY backend-libs ./backend-libs
COPY backend-private ./backend-private
WORKDIR /src/backend-private
RUN go mod download
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /server .

FROM golang:1.27-alpine AS wol-build
WORKDIR /src
ENV GOWORK=off
COPY backend-libs ./backend-libs
WORKDIR /src/backend-libs
RUN go mod download
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /wol ./cmd/wol

FROM alpine:3.23 AS wol
COPY --from=wol-build /wol /wol
CMD ["/wol"]

FROM alpine:3.23 AS prod
WORKDIR /app
RUN apk add --no-cache git git-daemon
COPY --from=build /server ./server
CMD ["./server"]
