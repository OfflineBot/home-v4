# The build context is the repository root: this backend is one module next to
# core and libs, and go resolves them through the replace directives.
FROM golang:1.27-alpine AS dev
WORKDIR /src
RUN go install github.com/air-verse/air@latest
ENV GOWORK=off
COPY backend-core ./backend-core
COPY backend-libs ./backend-libs
COPY backend-dhbw/go.mod backend-dhbw/go.sum ./backend-dhbw/
WORKDIR /src/backend-dhbw
RUN go mod download
CMD ["air"]

FROM golang:1.27-alpine AS build
WORKDIR /src
ENV GOWORK=off
COPY backend-core ./backend-core
COPY backend-libs ./backend-libs
COPY backend-dhbw ./backend-dhbw
WORKDIR /src/backend-dhbw
RUN go mod download
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /server .

FROM alpine:3.23 AS prod
WORKDIR /app
COPY --from=build /server ./server
CMD ["./server"]
