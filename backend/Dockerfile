# One image for every role; the command picks the role:
#   docker run barrapos api | ingress | push | worker | migrate
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/barrapos ./cmd/barrapos

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/barrapos /barrapos
USER nonroot:nonroot
ENTRYPOINT ["/barrapos"]
CMD ["api"]
