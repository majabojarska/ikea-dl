FROM golang:1.27-alpine AS build

RUN apk add --no-cache gcc musl-dev

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=1 go build -o /out/ikea-dl ./cmd/ikea-dl

FROM alpine:3.22

RUN apk add --no-cache ca-certificates

COPY --from=build /out/ikea-dl /usr/local/bin/ikea-dl

ENTRYPOINT ["ikea-dl"]
