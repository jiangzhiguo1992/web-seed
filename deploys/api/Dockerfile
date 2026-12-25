# 构建上下文：apps/api
# docker build -f deploys/api/Dockerfile apps/api
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/admin ./cmd/admin

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/admin /admin
EXPOSE 8080
ENTRYPOINT ["/admin"]
