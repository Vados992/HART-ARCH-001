FROM golang:1.27-alpine AS build
WORKDIR /src
COPY . .
RUN go mod download && go mod verify \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/hart-api ./cmd/hart-api \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/hart-migrate ./cmd/hart-migrate \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/hart-analytics ./cmd/hart-analytics
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/hart-sla ./cmd/hart-sla
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/hart-api /hart-api
COPY --from=build /out/hart-migrate /hart-migrate
COPY --from=build /out/hart-analytics /hart-analytics
COPY --from=build /out/hart-sla /hart-sla
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/hart-api"]
