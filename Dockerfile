FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY internal ./internal
ARG SERVICE
COPY cmd/${SERVICE} ./cmd/${SERVICE}
RUN CGO_ENABLED=0 go build -trimpath -o /out/service ./cmd/${SERVICE}

FROM scratch
COPY --from=build /out/service /service
ENTRYPOINT ["/service"]
