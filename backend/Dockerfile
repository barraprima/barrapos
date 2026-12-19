# One image for every role; the command picks the role:
#   docker run barrapos api | ingress | push | worker | migrate
# Cross-compiles on the build machine's platform (e.g. an arm64 Mac) for
# the target platform (the Lightsail server is amd64).
FROM --platform=$BUILDPLATFORM golang:1.24-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/barrapos ./cmd/barrapos

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/barrapos /barrapos
USER nonroot:nonroot
ENTRYPOINT ["/barrapos"]
CMD ["api"]
