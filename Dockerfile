# syntax=docker/dockerfile:1

FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26.6-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN go build -trimpath -ldflags="-s -w" -o /out/itsm ./cmd/itsm

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/itsm /itsm
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/itsm"]
CMD ["all"]
