FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/weatherparser ./cmd/weatherparser

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/weatherparser /weatherparser
USER nonroot:nonroot
ENTRYPOINT ["/weatherparser"]
