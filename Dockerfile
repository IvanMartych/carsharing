FROM golang:1.25.3-alpine3.22 AS build

WORKDIR /src
ENV GOTOOLCHAIN=local

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/carsharing ./cmd/api
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/admin ./cmd/admin
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/data ./cmd/data

FROM build AS test
CMD ["go", "test", "-count=1", "./..."]

FROM alpine:3.22.2 AS runtime
RUN apk add --no-cache ca-certificates

WORKDIR /app
COPY --from=build /out/carsharing /app/carsharing
COPY --from=build /out/migrate /app/migrate
COPY --from=build /out/admin /app/admin
COPY --from=build /out/data /app/data

USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/carsharing"]
