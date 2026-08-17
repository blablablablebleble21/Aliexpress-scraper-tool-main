FROM golang:1.26-alpine AS build
WORKDIR /src
COPY api/go.mod api/go.sum* ./
RUN go mod download
COPY api .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/wishlist-api ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/wishlist-api /wishlist-api
EXPOSE 8081
ENTRYPOINT ["/wishlist-api"]
