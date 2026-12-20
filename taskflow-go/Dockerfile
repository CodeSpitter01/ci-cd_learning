FROM golang:1.27.5-alpine AS builder

WORKDIR /src

COPY go.mod ./
COPY main.go ./
COPY static ./static

RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/taskflow-go \
    .

FROM gcr.io/distroless/static-debian13:nonroot

COPY --from=builder /out/taskflow-go /taskflow-go

EXPOSE 8080

USER nonroot:nonroot

ENTRYPOINT ["/taskflow-go"]
